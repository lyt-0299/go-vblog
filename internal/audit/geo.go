package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"

	maxminddb "github.com/oschwald/maxminddb-golang/v2"
)

type EventEnricher interface {
	// Enrich must return an event even when its optional dependency fails.
	Enrich(context.Context, Event) Event
}

type GeoEvidence struct {
	Status          string `json:"status"`
	Country         string `json:"country,omitempty"`
	Region          string `json:"region,omitempty"`
	City            string `json:"city,omitempty"`
	ASN             uint   `json:"asn,omitempty"`
	DatabaseVersion string `json:"database_version,omitempty"`
	DataSource      string `json:"data_source,omitempty"`
	Reason          string `json:"reason,omitempty"`
}

// GeoEnricher adds optional evidence to Event.Payload. It never turns a Geo
// lookup failure into an audit write failure.
type GeoEnricher struct {
	resolver *GeoResolver
	log      *slog.Logger
}

func NewGeoEnricher(resolver *GeoResolver, log *slog.Logger) (*GeoEnricher, error) {
	if resolver == nil || log == nil {
		return nil, errors.New("geo resolver and logger are required")
	}
	return &GeoEnricher{resolver: resolver, log: log}, nil
}

func (e *GeoEnricher) Enrich(ctx context.Context, event Event) Event {
	address, err := netip.ParseAddr(event.IP)
	if err != nil {
		return e.withEvidence(event, GeoEvidence{Status: "skipped", Reason: "invalid_ip"})
	}
	if address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() {
		return e.withEvidence(event, GeoEvidence{Status: "skipped", Reason: "private_or_local_ip"})
	}
	location, found, err := e.resolver.Resolve(ctx, address)
	if err != nil {
		e.log.Warn("geo audit enrichment degraded", "request_id", event.RequestID, "event_id", event.EventID, "error", err)
		return e.withEvidence(event, GeoEvidence{Status: "degraded", Reason: "lookup_failed"})
	}
	if !found {
		return e.withEvidence(event, GeoEvidence{Status: "unknown", DatabaseVersion: location.DatabaseVersion, Reason: "not_found"})
	}
	return e.withEvidence(event, GeoEvidence{
		Status: "resolved", Country: location.Country, Region: location.Region, City: location.City,
		ASN: location.ASN, DatabaseVersion: location.DatabaseVersion,
		DataSource: location.DataSource,
	})
}

func (e *GeoEnricher) withEvidence(event Event, evidence GeoEvidence) Event {
	payload := make(map[string]any)
	if len(event.Payload) > 0 {
		if err := json.Unmarshal(event.Payload, &payload); err != nil {
			e.log.Warn("skip geo evidence because audit payload is invalid", "request_id", event.RequestID, "event_id", event.EventID, "error", err)
			return event
		}
	}
	payload["geo_evidence"] = evidence
	encoded, err := json.Marshal(payload)
	if err != nil {
		e.log.Warn("encode geo audit evidence failed", "request_id", event.RequestID, "event_id", event.EventID, "error", err)
		return event
	}
	event.Payload = encoded
	return event
}

type GeoLocation struct {
	Country         string
	Region          string
	City            string
	ASN             uint
	DatabaseVersion string
	DataSource      string
}

type GeoDatabase interface {
	Lookup(netip.Addr) (GeoLocation, bool, error)
	Version() string
	Close() error
}

type maxMindRecord struct {
	Country struct {
		ISOCode string `maxminddb:"iso_code"`
	} `maxminddb:"country"`
	Subdivisions []struct {
		ISOCode string `maxminddb:"iso_code"`
	} `maxminddb:"subdivisions"`
	City struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"city"`
	Traits struct {
		ASN uint `maxminddb:"autonomous_system_number"`
	} `maxminddb:"traits"`
}

type MaxMindDatabase struct {
	reader  *maxminddb.Reader
	version string
}

func OpenMaxMindDatabase(path string) (*MaxMindDatabase, error) {
	reader, err := maxminddb.Open(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("open maxmind database: %w", err)
	}
	version := fmt.Sprintf("%s:%d", reader.Metadata.DatabaseType, reader.Metadata.BuildEpoch)
	return &MaxMindDatabase{reader: reader, version: version}, nil
}

func (d *MaxMindDatabase) Lookup(address netip.Addr) (GeoLocation, bool, error) {
	if d == nil || d.reader == nil {
		return GeoLocation{}, false, errors.New("maxmind database is not open")
	}
	var record maxMindRecord
	if err := d.reader.Lookup(address.Unmap()).Decode(&record); err != nil {
		return GeoLocation{}, false, fmt.Errorf("decode maxmind record: %w", err)
	}
	location := GeoLocation{Country: record.Country.ISOCode, City: record.City.Names["zh-CN"], ASN: record.Traits.ASN, DatabaseVersion: d.version, DataSource: "maxmind-mmdb"}
	if location.City == "" {
		location.City = record.City.Names["en"]
	}
	if len(record.Subdivisions) > 0 {
		location.Region = record.Subdivisions[0].ISOCode
	}
	found := location.Country != "" || location.Region != "" || location.City != "" || location.ASN != 0
	return location, found, nil
}

func (d *MaxMindDatabase) Version() string { return d.version }
func (d *MaxMindDatabase) Close() error {
	if d == nil || d.reader == nil {
		return nil
	}
	return d.reader.Close()
}

// GeoResolver keeps the current database behind a lock so a validated new file can replace it without a lookup gap.
type GeoResolver struct {
	mu sync.RWMutex
	db GeoDatabase
}

func NewGeoResolver(db GeoDatabase) (*GeoResolver, error) {
	if db == nil {
		return nil, errors.New("geo database is required")
	}
	return &GeoResolver{db: db}, nil
}

func (r *GeoResolver) Resolve(ctx context.Context, address netip.Addr) (GeoLocation, bool, error) {
	if err := ctx.Err(); err != nil {
		return GeoLocation{}, false, err
	}
	if !address.IsValid() {
		return GeoLocation{}, false, errors.New("valid IP address is required")
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.db == nil {
		return GeoLocation{}, false, errors.New("geo resolver is closed")
	}
	return r.db.Lookup(address)
}

func (r *GeoResolver) Replace(next GeoDatabase) error {
	if next == nil {
		return errors.New("replacement geo database is required")
	}
	r.mu.Lock()
	previous := r.db
	r.db = next
	r.mu.Unlock()
	if previous != nil {
		return previous.Close()
	}
	return nil
}

func (r *GeoResolver) Reload(path string) error {
	// Open and metadata validation happen before Replace, so a bad download never removes the healthy reader.
	next, err := OpenMaxMindDatabase(path)
	if err != nil {
		return err
	}
	return r.Replace(next)
}

// ReloadVerified checks the downloaded artifact before opening it. A missing,
// corrupt or checksum-mismatched file never replaces the healthy reader.
func (r *GeoResolver) ReloadVerified(path, expectedSHA256 string) error {
	if err := verifyFileSHA256(path, expectedSHA256); err != nil {
		return fmt.Errorf("verify maxmind database artifact: %w", err)
	}
	return r.Reload(path)
}

func verifyFileSHA256(path, expected string) error {
	expected = strings.ToLower(strings.TrimSpace(expected))
	if len(expected) != sha256.Size*2 {
		return errors.New("expected MMDB SHA-256 must be 64 hexadecimal characters")
	}
	if _, err := hex.DecodeString(expected); err != nil {
		return errors.New("expected MMDB SHA-256 is not hexadecimal")
	}
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return fmt.Errorf("read MMDB artifact: %w", err)
	}
	actual := sha256.Sum256(data)
	if hex.EncodeToString(actual[:]) != expected {
		return fmt.Errorf("MMDB checksum mismatch: got %s", hex.EncodeToString(actual[:]))
	}
	return nil
}

func (r *GeoResolver) Close() error {
	r.mu.Lock()
	previous := r.db
	r.db = nil
	r.mu.Unlock()
	if previous != nil {
		return previous.Close()
	}
	return nil
}
