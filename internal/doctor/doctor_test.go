package doctor

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type checkFunc struct {
	name string
	run  func(context.Context) error
}

func (c checkFunc) Name() string                  { return c.name }
func (c checkFunc) Run(ctx context.Context) error { return c.run(ctx) }

func TestRunnerKeepsEvidenceForEveryCheck(t *testing.T) {
	runner := New(
		checkFunc{name: "pass", run: func(context.Context) error { return nil }},
		checkFunc{name: "fail", run: func(context.Context) error { return errors.New("dependency unavailable") }},
	)
	results := runner.Run(context.Background())
	if len(results) != 2 || !results[0].OK || results[1].OK {
		t.Fatalf("unexpected results: %#v", results)
	}
	if AllOK(results) {
		t.Fatal("AllOK must be false when one check failed")
	}
}

func TestHTTPCheck(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	err := (HTTPCheck{URL: server.URL, Client: server.Client()}).Run(context.Background())
	if err == nil {
		t.Fatal("expected non-2xx readiness to fail")
	}
}
