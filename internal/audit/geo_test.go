package audit

import (
	"context"
	"errors"
	"net/netip"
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
