package audit

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"path/filepath"
	"sync"

	maxminddb "github.com/oschwald/maxminddb-golang/v2"
)

type GeoLocation struct {
	Country         string
	Region          string
	City            string
	ASN             uint
	DatabaseVersion string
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
	location := GeoLocation{Country: record.Country.ISOCode, City: record.City.Names["zh-CN"], ASN: record.Traits.ASN, DatabaseVersion: d.version}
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
