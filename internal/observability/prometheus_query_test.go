package observability

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPrometheusClientUsesFixedQuery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Query().Get("query"), "histogram_quantile") {
			t.Fatalf("query=%q", r.URL.Query().Get("query"))
		}
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[]}}`))
	}))
	defer server.Close()
	client, _ := NewPrometheusClient(server.URL, &http.Client{Timeout: time.Second})
	result, err := client.Query(context.Background(), "http_p95_seconds", time.Time{})
	if err != nil || result.Name != "http_p95_seconds" || len(result.Data) == 0 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}

func TestPrometheusClientRejectsArbitraryPromQL(t *testing.T) {
	client, _ := NewPrometheusClient("http://prometheus.local", &http.Client{Timeout: time.Second})
	_, err := client.Query(context.Background(), `up or vector(1)`, time.Time{})
	if err == nil {
		t.Fatal("expected arbitrary query rejection")
	}
}

func TestPrometheusClientReportsUpstreamError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`prometheus is restarting`))
	}))
	defer server.Close()
	client, _ := NewPrometheusClient(server.URL, &http.Client{Timeout: time.Second})
	_, err := client.Query(context.Background(), "running_jobs", time.Time{})
	if err == nil || !strings.Contains(err.Error(), "status=503") {
		t.Fatalf("err=%v", err)
	}
}
