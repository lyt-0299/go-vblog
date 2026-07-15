package audit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/netip"
	"os"
	"strings"
	"testing"
)

type fakeGeoDatabase struct {
	location GeoLocation
	found    bool
	err      error
	closed   bool
}

func (f *fakeGeoDatabase) Lookup(netip.Addr) (GeoLocation, bool, error) {
	return f.location, f.found, f.err
}
func (f *fakeGeoDatabase) Version() string { return f.location.DatabaseVersion }
func (f *fakeGeoDatabase) Close() error    { f.closed = true; return nil }

func TestGeoResolverReturnsVersionedLocation(t *testing.T) {
	db := &fakeGeoDatabase{found: true, location: GeoLocation{Country: "CN", Region: "SH", DatabaseVersion: "GeoLite2-City:7"}}
	resolver, _ := NewGeoResolver(db)
	location, found, err := resolver.Resolve(context.Background(), netip.MustParseAddr("203.0.113.9"))
	if err != nil || !found || location.DatabaseVersion != "GeoLite2-City:7" {
		t.Fatalf("location=%+v found=%v err=%v", location, found, err)
	}
}

func TestGeoResolverReplaceClosesOldDatabase(t *testing.T) {
	oldDB := &fakeGeoDatabase{}
	newDB := &fakeGeoDatabase{found: true, location: GeoLocation{Country: "US", DatabaseVersion: "new"}}
	resolver, _ := NewGeoResolver(oldDB)
	if err := resolver.Replace(newDB); err != nil {
		t.Fatal(err)
	}
	if !oldDB.closed || newDB.closed {
		t.Fatalf("old closed=%v new closed=%v", oldDB.closed, newDB.closed)
	}
}

func TestGeoResolverHonorsCanceledContext(t *testing.T) {
	resolver, _ := NewGeoResolver(&fakeGeoDatabase{err: errors.New("must not be called")})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := resolver.Resolve(ctx, netip.MustParseAddr("203.0.113.9"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
}

func TestGeoEnricherAddsVersionedEvidence(t *testing.T) {
	resolver, _ := NewGeoResolver(&fakeGeoDatabase{found: true, location: GeoLocation{
		Country: "CN", Region: "SH", ASN: 64512, DatabaseVersion: "GeoLite2-City:7", DataSource: "test-mmdb",
	}})
	enricher, _ := NewGeoEnricher(resolver, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	event := enricher.Enrich(context.Background(), Event{IP: "203.0.113.9", Payload: []byte(`{"action":"login"}`)})
	var payload struct {
		Geo GeoEvidence `json:"geo_evidence"`
	}
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Geo.Status != "resolved" || payload.Geo.DatabaseVersion != "GeoLite2-City:7" {
		t.Fatalf("evidence=%+v", payload.Geo)
	}
}

func TestGeoResolverReloadVerifiedKeepsOldReaderOnChecksumOrFileFailure(t *testing.T) {
	oldDB := &fakeGeoDatabase{found: true, location: GeoLocation{Country: "CN", DatabaseVersion: "old", DataSource: "old-mmdb"}}
	resolver, _ := NewGeoResolver(oldDB)
	path := t.TempDir() + "/GeoLite2-City.mmdb"
	data := []byte("corrupt mmdb payload")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := resolver.ReloadVerified(path, strings.Repeat("0", 64)); err == nil {
		t.Fatal("expected checksum mismatch")
	}
	if oldDB.closed {
		t.Fatal("checksum failure closed the healthy reader")
	}
	sum := sha256.Sum256(data)
	if err := resolver.ReloadVerified(path, hex.EncodeToString(sum[:])); err == nil {
		t.Fatal("expected corrupt MMDB open failure")
	}
	location, found, err := resolver.Resolve(context.Background(), netip.MustParseAddr("203.0.113.9"))
	if err != nil || !found || location.DatabaseVersion != "old" || oldDB.closed {
		t.Fatalf("old reader was not retained: location=%+v found=%v closed=%v err=%v", location, found, oldDB.closed, err)
	}
}

func TestVerifyFileSHA256RejectsMissingAndMalformedChecksums(t *testing.T) {
	path := t.TempDir() + "/db.mmdb"
	if err := verifyFileSHA256(path, strings.Repeat("0", 64)); err == nil || !strings.Contains(err.Error(), "read MMDB") {
		t.Fatalf("expected missing file diagnostic, got %v", err)
	}
	if err := verifyFileSHA256(path, "not-a-checksum"); err == nil {
		t.Fatal("expected malformed checksum error")
	}
}

func TestGeoEnricherFailureKeepsAuditEventWritable(t *testing.T) {
	lookupErr := errors.New("mmdb read failed")
	resolver, _ := NewGeoResolver(&fakeGeoDatabase{err: lookupErr})
	var logs bytes.Buffer
	enricher, _ := NewGeoEnricher(resolver, slog.New(slog.NewJSONHandler(&logs, nil)))
	original := Event{EventID: "evt-1", RequestID: "req-1", IP: "203.0.113.9", Payload: []byte(`{}`)}
	event := enricher.Enrich(context.Background(), original)
	if event.EventID != original.EventID || !bytes.Contains(event.Payload, []byte(`"status":"degraded"`)) {
		t.Fatalf("event=%+v payload=%s", event, event.Payload)
	}
	if !bytes.Contains(logs.Bytes(), []byte("geo audit enrichment degraded")) {
		t.Fatalf("logs=%s", logs.String())
	}
}

func TestGeoEnricherSkipsPrivateAddressWithoutLookup(t *testing.T) {
	db := &fakeGeoDatabase{err: errors.New("must not be called")}
	resolver, _ := NewGeoResolver(db)
	enricher, _ := NewGeoEnricher(resolver, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	event := enricher.Enrich(context.Background(), Event{IP: "10.0.0.8", Payload: []byte(`{}`)})
	if !bytes.Contains(event.Payload, []byte(`"reason":"private_or_local_ip"`)) {
		t.Fatalf("payload=%s", event.Payload)
	}
}
