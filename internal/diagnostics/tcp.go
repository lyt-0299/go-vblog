package diagnostics

import (
	"context"
	"fmt"
	"net"
)

// ProbeTCP verifies that a TCP handshake can be established within ctx.
// It does not validate TLS, authentication, or an application-level protocol.
func ProbeTCP(ctx context.Context, address string) error {
	// SplitHostPort 先拒绝缺端口或格式错误，避免把配置错误误报成网络故障。
	if _, _, err := net.SplitHostPort(address); err != nil {
		return fmt.Errorf("invalid TCP address %q: %w", address, err)
	}

	// [标准库 net] Dialer 继承上游 Context；调用方决定这次探测的总时间预算。
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("dial TCP %s: %w", address, err)
	}
	// ProbeTCP 只证明握手成功，不发送 HTTP/MySQL/Redis 等应用层数据。
	if err := conn.Close(); err != nil {
		return fmt.Errorf("close TCP probe %s: %w", address, err)
	}
	return nil
}
