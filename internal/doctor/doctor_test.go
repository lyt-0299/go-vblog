package doctor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vblog-stage1-book-api/internal/config"
)

type checkFunc struct {
	name string
	run  func(context.Context) error
}

func (c checkFunc) Name() string                  { return c.name }
func (c checkFunc) Run(ctx context.Context) error { return c.run(ctx) }

func TestRunnerKeepsOrderedEvidenceAndSafeErrors(t *testing.T) {
	secret := "user:secret@tcp(database:3306)"
	runner := New(time.Second,
		checkFunc{name: "pass", run: func(context.Context) error { return nil }},
		checkFunc{name: "fail", run: func(context.Context) error {
			return fail("DATABASE_UNAVAILABLE", "database unavailable", errors.New(secret))
		}},
	)
	report := runner.Run(context.Background())
	if report.Healthy() || len(report.Checks) != 2 || report.Checks[0].Name != "pass" || report.Checks[1].Code != "DATABASE_UNAVAILABLE" {
		t.Fatalf("report=%#v", report)
	}
	var output bytes.Buffer
	if err := WriteJSON(&output, report); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), secret) {
		t.Fatalf("report leaked underlying error: %s", output.String())
	}
	var decoded Report
	if err := json.Unmarshal(output.Bytes(), &decoded); err != nil || decoded.SchemaVersion != SchemaVersion {
		t.Fatalf("decode=%v report=%#v", err, decoded)
	}
}

func TestRunnerTreatsEmptyAndCanceledRunsAsUnhealthy(t *testing.T) {
	if report := New(time.Second).Run(context.Background()); report.Healthy() {
		t.Fatal("empty runner must not report healthy")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	called := false
	report := New(time.Second, checkFunc{name: "database", run: func(context.Context) error {
		called = true
		return nil
	}}).Run(ctx)
	if called || report.Healthy() || report.Checks[0].Code != "CONTEXT_CANCELED" {
		t.Fatalf("called=%v report=%#v", called, report)
	}
}

type fakeDatabase struct {
	pingErr error
	closed  bool
}

func (d *fakeDatabase) PingContext(context.Context) error { return d.pingErr }
func (d *fakeDatabase) Close() error                      { d.closed = true; return nil }

func TestDatabaseCheckClosesHandleAndRedactsCause(t *testing.T) {
	db := &fakeDatabase{pingErr: errors.New("password=secret")}
	err := (DatabaseCheck{
		Config: config.DatabaseConfig{Driver: "mysql", DSN: "secret"},
		Open:   func(config.DatabaseConfig) (Database, error) { return db, nil },
	}).Run(context.Background())
	if err == nil || !db.closed {
		t.Fatalf("error=%v closed=%v", err, db.closed)
	}
	code, message := safeFailure(err)
	if code != "DATABASE_UNAVAILABLE" || strings.Contains(message, "secret") {
		t.Fatalf("code=%q message=%q", code, message)
	}
}

func TestHTTPCheckFailureBoundaries(t *testing.T) {
	tests := []struct {
		name string
		url  func(*httptest.Server) string
		fn   http.HandlerFunc
		code string
	}{
		{name: "non 2xx", url: func(s *httptest.Server) string { return s.URL }, fn: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }, code: "UNEXPECTED_STATUS"},
		{name: "too large", url: func(s *httptest.Server) string { return s.URL }, fn: func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(strings.Repeat("x", (32<<10)+1))) }, code: "RESPONSE_TOO_LARGE"},
		{name: "timeout", url: func(s *httptest.Server) string { return s.URL }, fn: func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }, code: "TIMEOUT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(tt.fn)
			defer server.Close()
			ctx := context.Background()
			if tt.code == "TIMEOUT" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 20*time.Millisecond)
				defer cancel()
			}
			err := (HTTPCheck{URL: tt.url(server), Client: server.Client()}).Run(ctx)
			code, _ := safeFailure(err)
			if code != tt.code {
				t.Fatalf("error=%v code=%q want=%q", err, code, tt.code)
			}
		})
	}
}

func TestHTTPCheckRejectsUnsafeURLBeforeRequest(t *testing.T) {
	for _, rawURL := range []string{"file:///etc/passwd", "http://user:secret@example.com/readyz", "localhost:8081/readyz"} {
		err := (HTTPCheck{URL: rawURL}).Run(context.Background())
		code, _ := safeFailure(err)
		if code != "INVALID_URL" {
			t.Fatalf("url=%q error=%v code=%q", rawURL, err, code)
		}
	}
}
