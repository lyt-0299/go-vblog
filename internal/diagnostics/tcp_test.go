package diagnostics

import (
	"context"
	"errors"
	"net"
	"testing"
)

func TestProbeTCPSucceedsAgainstLocalListener(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	accepted := make(chan struct{})
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr == nil {
			_ = conn.Close()
			close(accepted)
		}
	}()

	if err := ProbeTCP(context.Background(), listener.Addr().String()); err != nil {
		t.Fatalf("probe local listener: %v", err)
	}
	<-accepted
}

func TestProbeTCPRejectsInvalidAddress(t *testing.T) {
	if err := ProbeTCP(context.Background(), "missing-port"); err == nil {
		t.Fatal("expected invalid address error")
	}
}

func TestProbeTCPRespectsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := ProbeTCP(ctx, "127.0.0.1:1")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
