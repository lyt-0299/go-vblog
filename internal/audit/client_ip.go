package audit

import (
	"fmt"
	"net"
	"net/netip"
	"strings"
)

// ClientIPResolver trusts forwarded addresses only when the direct peer belongs to a configured proxy CIDR.
type ClientIPResolver struct {
	trusted []netip.Prefix
}

func NewClientIPResolver(trusted []netip.Prefix) *ClientIPResolver {
	return &ClientIPResolver{trusted: append([]netip.Prefix(nil), trusted...)}
}

func (r *ClientIPResolver) Resolve(remoteAddr, forwardedFor string) (netip.Addr, error) {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("parse remote address: %w", err)
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("parse peer IP: %w", err)
	}
	peer = peer.Unmap()
	if !r.isTrusted(peer) {
		return peer, nil
	}

	chain, err := parseForwardedFor(forwardedFor)
	if err != nil {
		return netip.Addr{}, err
	}
	for i := len(chain) - 1; i >= 0; i-- {
		if !r.isTrusted(chain[i]) {
			return chain[i], nil
		}
	}
	return peer, nil
}

func (r *ClientIPResolver) isTrusted(address netip.Addr) bool {
	for _, prefix := range r.trusted {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}

func parseForwardedFor(value string) ([]netip.Addr, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	parts := strings.Split(value, ",")
	addresses := make([]netip.Addr, 0, len(parts))
	for _, part := range parts {
		address, err := netip.ParseAddr(strings.TrimSpace(part))
		if err != nil {
			return nil, fmt.Errorf("parse X-Forwarded-For address: %w", err)
		}
		addresses = append(addresses, address.Unmap())
	}
	return addresses, nil
}
