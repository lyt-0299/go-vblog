package diagnostics

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testToken = "stage17-diagnostics-token"

func TestNewHandlerRejectsUnsafeTokens(t *testing.T) {
	for _, token := range []string{"", "too-short", "sixteen bytes bad "} {
		if _, err := NewHandler(token); err == nil {
			t.Fatalf("NewHandler(%q) expected error", token)
		}
	}
}

func TestHandlerAuthenticationAndPrivateMux(t *testing.T) {
	handler, err := NewHandler(testToken)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name       string
		path       string
		auth       string
		wantStatus int
	}{
		{name: "missing header", path: "/debug/pprof/", wantStatus: http.StatusUnauthorized},
		{name: "missing bearer scheme", path: "/debug/pprof/", auth: testToken, wantStatus: http.StatusUnauthorized},
		{name: "wrong token same length", path: "/debug/pprof/", auth: "Bearer stage17-diagnostics-wrong", wantStatus: http.StatusUnauthorized},
		{name: "index", path: "/debug/pprof/", auth: "Bearer " + testToken, wantStatus: http.StatusOK},
		{name: "goroutine", path: "/debug/pprof/goroutine?debug=1", auth: "Bearer " + testToken, wantStatus: http.StatusOK},
		{name: "business route is absent", path: "/healthz", auth: "Bearer " + testToken, wantStatus: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, http.NoBody)
			if tt.auth != "" {
				req.Header.Set("Authorization", tt.auth)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			if response.Code != tt.wantStatus {
				t.Fatalf("status=%d body=%q want=%d", response.Code, response.Body.String(), tt.wantStatus)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control=%q", got)
			}
			if tt.wantStatus == http.StatusUnauthorized && response.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatal("401 response is missing WWW-Authenticate: Bearer")
			}
		})
	}
}

func TestServerLifecycle(t *testing.T) {
	server, err := NewServer("127.0.0.1:0", testToken, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Init(t.Context()); err != nil {
		t.Fatalf("Init: %v", err)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+server.Addr()+"/debug/pprof/", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	client := &http.Client{Timeout: time.Second}
	response, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET diagnostics: %v", err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", response.StatusCode)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := server.Destroy(shutdownCtx); err != nil {
		t.Fatalf("Destroy: %v", err)
	}
	if err := server.Destroy(shutdownCtx); err != nil {
		t.Fatalf("second Destroy: %v", err)
	}
}

func TestServerInitReportsOccupiedPort(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	server, err := NewServer(listener.Addr().String(), testToken, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Init(t.Context()); err == nil || !strings.Contains(err.Error(), "listen diagnostics") {
		t.Fatalf("Init error=%v", err)
	}
}

func TestServerDestroyReportsUnexpectedServeError(t *testing.T) {
	server, err := NewServer("127.0.0.1:0", testToken, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Init(t.Context()); err != nil {
		t.Fatal(err)
	}

	server.mu.RLock()
	listener := server.listener
	serveErr := server.serveErr
	server.mu.RUnlock()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	var runErr error
	select {
	case runErr = <-serveErr:
	case <-time.After(time.Second):
		t.Fatal("Serve did not report listener failure")
	}
	if runErr == nil || errors.Is(runErr, http.ErrServerClosed) {
		t.Fatalf("Serve error=%v, want unexpected listener error", runErr)
	}
	// Put the observed error back so Destroy remains the public owner that surfaces it.
	serveErr <- runErr

	shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := server.Destroy(shutdownCtx); err == nil || !strings.Contains(err.Error(), "serve diagnostics") {
		t.Fatalf("Destroy error=%v", err)
	}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
