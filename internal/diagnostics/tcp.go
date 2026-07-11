package diagnostics

import (
	"context"
	"fmt"
	"net"
)

// ProbeTCP verifies that a TCP handshake can be established within ctx.
// It does not validate TLS, authentication, or an application-level protocol.
func ProbeTCP(ctx context.Context, address string) error {
	if _, _, err := net.SplitHostPort(address); err != nil {
		return fmt.Errorf("invalid TCP address %q: %w", address, err)
	}

	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("dial TCP %s: %w", address, err)
	}
	if err := conn.Close(); err != nil {
		return fmt.Errorf("close TCP probe %s: %w", address, err)
	}
	return nil
}
