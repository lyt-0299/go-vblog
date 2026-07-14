package observability

import (
	"context"
	"errors"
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

	client, err := NewPrometheusClient(server.URL, &http.Client{Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.Query(context.Background(), "vblog_http_p95_seconds", time.Time{})
	if err != nil || result.Name != "vblog_http_p95_seconds" || len(result.Data) == 0 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}

func TestPrometheusClientRejectsArbitraryPromQL(t *testing.T) {
	client, err := NewPrometheusClient(
		"http://prometheus.local",
		&http.Client{Timeout: time.Second},
	)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Query(context.Background(), `up or vector(1)`, time.Time{})
	if !errors.Is(err, ErrQueryNotAllowed) {
		t.Fatalf("err=%v", err)
	}
}

func TestPrometheusClientReportsUpstreamError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`prometheus is restarting`))
	}))
	defer server.Close()

	client, _ := NewPrometheusClient(server.URL, &http.Client{Timeout: time.Second})
	_, err := client.Query(context.Background(), "vblog_release_pending", time.Time{})
	if !errors.Is(err, ErrUpstreamStatus) {
		t.Fatalf("err=%v", err)
	}
}

func TestPrometheusClientDistinguishesSemanticQueryError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(
			`{"status":"error","errorType":"bad_data","error":"invalid expression"}`,
		))
	}))
	defer server.Close()

	client, _ := NewPrometheusClient(server.URL, &http.Client{Timeout: time.Second})
	_, err := client.Query(context.Background(), "vblog_release_pending", time.Time{})
	if !errors.Is(err, ErrQueryFailed) || errors.Is(err, ErrUpstreamStatus) {
		t.Fatalf("err=%v", err)
	}
	if got := publicQueryError(err); got != "query_error" {
		t.Fatalf("public error=%q", got)
	}
}

func TestPrometheusClientRejectsInvalidAndOversizedResponses(t *testing.T) {
	t.Run("bad json", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"status":`))
		}))
		defer server.Close()
		client, _ := NewPrometheusClient(server.URL, &http.Client{Timeout: time.Second})
		_, err := client.Query(context.Background(), "vblog_release_pending", time.Time{})
		if !errors.Is(err, ErrInvalidResponse) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("invalid data", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"matrix","result":[]}}`))
		}))
		defer server.Close()
		client, _ := NewPrometheusClient(server.URL, &http.Client{Timeout: time.Second})
		_, err := client.Query(context.Background(), "vblog_release_pending", time.Time{})
		if !errors.Is(err, ErrInvalidResponse) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("too large", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(strings.Repeat("x", int(maxPrometheusBody)+1)))
		}))
		defer server.Close()
		client, _ := NewPrometheusClient(server.URL, &http.Client{Timeout: time.Second})
		_, err := client.Query(context.Background(), "vblog_release_pending", time.Time{})
		if !errors.Is(err, ErrResponseTooLarge) {
			t.Fatalf("err=%v", err)
		}
	})
}

func TestPrometheusClientHonorsCanceledContext(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		time.Sleep(100 * time.Millisecond)
	}))
	defer server.Close()
	client, _ := NewPrometheusClient(server.URL, &http.Client{Timeout: time.Second})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := client.Query(ctx, "vblog_release_pending", time.Time{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
}

func TestPrometheusClientHonorsContextDeadline(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()
	client, _ := NewPrometheusClient(server.URL, &http.Client{Timeout: time.Second})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	_, err := client.Query(ctx, "vblog_release_pending", time.Time{})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err=%v", err)
	}
}
