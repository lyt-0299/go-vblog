package cmdb

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGitLabClientListProjectsReadsPagination(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") != "secret" || r.URL.Query().Get("page") != "2" {
			t.Fatalf("unexpected request token=%q query=%s", r.Header.Get("PRIVATE-TOKEN"), r.URL.RawQuery)
		}
		w.Header().Set("X-Next-Page", "3")
		_, _ = w.Write([]byte(`[{"id":7,"name":"agent","path_with_namespace":"ops/agent"}]`))
	}))
	defer server.Close()

	client, err := NewGitLabClient(server.URL, "secret", &http.Client{Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	page, err := client.ListProjects(context.Background(), 2, 50)
	if err != nil {
		t.Fatal(err)
	}
	if page.NextPage != 3 || len(page.Items) != 1 || page.Items[0].ID != 7 {
		t.Fatalf("page=%+v", page)
	}
}

func TestGitLabClientListProjectsReportsRateLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "2")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	client, _ := NewGitLabClient(server.URL, "", &http.Client{Timeout: time.Second})

	_, err := client.ListProjects(context.Background(), 1, 100)
	if !errors.Is(err, ErrGitLabRateLimited) {
		t.Fatalf("err=%v", err)
	}
}
