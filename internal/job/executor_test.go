package job

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type discardLogWriter struct{}

func (discardLogWriter) Write(context.Context, string, string) error { return nil }

func TestHTTPProbeExecutorRejectsUnsafeTargetsBeforeNetworkIO(t *testing.T) {
	executor := NewHTTPProbeExecutor()
	tests := []struct {
		name string
		url  string
	}{
		{name: "file scheme", url: "file:///etc/passwd"},
		{name: "localhost", url: "http://localhost:8080/debug"},
		{name: "loopback IPv4", url: "http://127.0.0.1/metrics"},
		{name: "link local metadata", url: "http://169.254.169.254/latest/meta-data"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, _ := json.Marshal(map[string]string{"url": tt.url})
			_, err := executor.Execute(context.Background(), raw, discardLogWriter{})
			if err == nil || !strings.Contains(err.Error(), "not allowed") &&
				!strings.Contains(err.Error(), "scheme") && !strings.Contains(err.Error(), "invalid probe URL") {
				t.Fatalf("expected target validation error for %q, got %v", tt.url, err)
			}
		})
	}
}

func TestValidateProbeURLAcceptsPublicHTTP(t *testing.T) {
	if err := validateProbeURL("https://example.com/healthz"); err != nil {
		t.Fatalf("expected public HTTPS URL to pass validation: %v", err)
	}
}
