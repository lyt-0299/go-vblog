package pipeline

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClientSubmitUsesTypedContractAndTrustedHeaders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/jobs" {
			t.Fatalf("method=%s path=%s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-User-ID") != "7" || r.Header.Get("X-Request-ID") != "request-7" {
			t.Fatalf("user=%q request=%q", r.Header.Get("X-User-ID"), r.Header.Get("X-Request-ID"))
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"kind":"node.snapshot","node_id":3}` {
			t.Fatalf("body=%s", body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"data":{"id":42,"kind":"node.snapshot","node_id":3,"status":"queued","result":{"ok":true}}}`)
	}))
	defer server.Close()
	client, err := NewClient(server.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	item, err := client.SubmitJob(context.Background(), Identity{UserID: 7, RequestID: "request-7"}, SubmitJobInput{
		Kind: KindNodeSnapshot, NodeID: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if item.ID != 42 || item.Status != StatusQueued || string(item.Result) != `{"ok":true}` {
		t.Fatalf("job=%#v result=%s", item, item.Result)
	}
}

func TestClientListEncodesFiltersAndNormalizesNilItems(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("status"); got != "running" {
			t.Fatalf("status=%q", got)
		}
		if r.URL.Query().Get("page") != "2" || r.URL.Query().Get("page_size") != "30" {
			t.Fatalf("query=%s", r.URL.RawQuery)
		}
		_, _ = io.WriteString(w, `{"data":{"items":null,"total":0,"page":2,"page_size":30}}`)
	}))
	defer server.Close()
	client, _ := NewClient(server.URL, time.Second)
	page, err := client.ListJobs(context.Background(), Identity{UserID: 7, RequestID: "request-8"}, ListJobsQuery{
		Status: StatusRunning, Page: 2, PageSize: 30,
	})
	if err != nil {
		t.Fatal(err)
	}
	if page.Items == nil || len(page.Items) != 0 {
		t.Fatalf("items=%#v", page.Items)
	}
}

func TestClientPreservesRemoteErrorRequestID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":{"code":"NOT_FOUND","message":"job not found","request_id":"pipeline-9"}}`)
	}))
	defer server.Close()
	client, _ := NewClient(server.URL, time.Second)
	_, err := client.GetJob(context.Background(), Identity{UserID: 7, RequestID: "request-9"}, 9)
	var remote *RemoteError
	if !errors.As(err, &remote) || remote.Status != http.StatusNotFound || remote.RequestID != "pipeline-9" {
		t.Fatalf("error=%#v", err)
	}
}

func TestClientClassifiesTimeoutAndOversizedBody(t *testing.T) {
	t.Run("timeout", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			time.Sleep(50 * time.Millisecond)
			_, _ = io.WriteString(w, `{"data":{"items":[]}}`)
		}))
		defer server.Close()
		client, _ := NewClient(server.URL, 5*time.Millisecond)
		_, err := client.ListJobs(context.Background(), Identity{UserID: 7, RequestID: "request-10"}, ListJobsQuery{Page: 1, PageSize: 20})
		if !errors.Is(err, ErrTimeout) {
			t.Fatalf("error=%v", err)
		}
	})

	t.Run("timeout while reading body", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush() // 先交付响应头，再让超时发生在 ReadAll。
			time.Sleep(50 * time.Millisecond)
			_, _ = io.WriteString(w, `{"data":{"items":[]}}`)
		}))
		defer server.Close()
		client, _ := NewClient(server.URL, 5*time.Millisecond)
		_, err := client.ListJobs(context.Background(), Identity{UserID: 7, RequestID: "request-body-timeout"}, ListJobsQuery{Page: 1, PageSize: 20})
		if !errors.Is(err, ErrTimeout) {
			t.Fatalf("error=%v", err)
		}
	})

	t.Run("body limit", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, strings.Repeat("x", int(maxResponseBytes)+1))
		}))
		defer server.Close()
		client, _ := NewClient(server.URL, time.Second)
		_, err := client.ListJobs(context.Background(), Identity{UserID: 7, RequestID: "request-11"}, ListJobsQuery{Page: 1, PageSize: 20})
		if !errors.Is(err, ErrBadResponse) {
			t.Fatalf("error=%v", err)
		}
	})
}

func TestClientDoesNotForwardIdentityAcrossRedirects(t *testing.T) {
	redirectTargetCalled := false
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		redirectTargetCalled = true
	}))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", target.URL)
		w.WriteHeader(http.StatusFound)
	}))
	defer source.Close()
	client, _ := NewClient(source.URL, time.Second)
	_, err := client.ListJobs(context.Background(), Identity{UserID: 7, RequestID: "request-12"}, ListJobsQuery{Page: 1, PageSize: 20})
	if !errors.Is(err, ErrBadResponse) || redirectTargetCalled {
		t.Fatalf("error=%v redirect target called=%v", err, redirectTargetCalled)
	}
}
