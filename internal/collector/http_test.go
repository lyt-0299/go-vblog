package collector

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHTTPCollector(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"state":"ready","value":7.5}`))
	}))
	defer server.Close()

	collector, err := NewHTTPCollector(server.Client(), 1024)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 7, 12, 1, 2, 3, 0, time.UTC)
	collector.clock = func() time.Time { return now }
	got, err := collector.Collect(context.Background(), Target{ID: "node-1", URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if got.TargetID != "node-1" || got.State != "ready" || got.Value != 7.5 {
		t.Fatalf("observation = %#v", got)
	}
}

func TestHTTPCollectorReturnsTypedStatusError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	collector, _ := NewHTTPCollector(server.Client(), 1024)
	_, err := collector.Collect(context.Background(), Target{ID: "node-1", URL: server.URL})
	var statusErr HTTPStatusError
	if !errors.As(err, &statusErr) || statusErr.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("error = %v", err)
	}
}
