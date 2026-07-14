package audit

import (
	"net/netip"
	"testing"
)

func TestClientIPResolverIgnoresSpoofedHeaderFromDirectClient(t *testing.T) {
	resolver := NewClientIPResolver([]netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")})
	address, err := resolver.Resolve("203.0.113.9:43210", "198.51.100.7")
	if err != nil {
		t.Fatal(err)
	}
	if address.String() != "203.0.113.9" {
		t.Fatalf("unexpected address: %s", address)
	}
}

func TestClientIPResolverRemovesTrustedProxyHopsFromRight(t *testing.T) {
	resolver := NewClientIPResolver([]netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("192.168.0.0/16"),
	})
	address, err := resolver.Resolve("10.0.0.8:443", "198.51.100.7, 192.168.1.10")
	if err != nil {
		t.Fatal(err)
	}
	if address.String() != "198.51.100.7" {
		t.Fatalf("unexpected address: %s", address)
	}
}

func TestClientIPResolverSupportsIPv4MappedIPv6(t *testing.T) {
	resolver := NewClientIPResolver(nil)
	address, err := resolver.Resolve("[::ffff:203.0.113.9]:443", "")
	if err != nil {
		t.Fatal(err)
	}
	if address.String() != "203.0.113.9" {
		t.Fatalf("unexpected address: %s", address)
	}
}

func TestClientIPResolverRejectsMalformedForwardedChain(t *testing.T) {
	resolver := NewClientIPResolver([]netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")})
	if _, err := resolver.Resolve("10.0.0.8:443", "203.0.113.9, not-an-ip"); err == nil {
		t.Fatal("expected malformed forwarded chain error")
	}
}
