package diagnostics

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandlerRequiresToken(t *testing.T) {
	handler, err := NewHandler(Config{Token: "stage17-test-token"})
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodGet, "/debug/pprof/goroutine?debug=1", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("without token status = %d", response.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/debug/pprof/goroutine?debug=1", nil)
	request.Header.Set("Authorization", "Bearer stage17-test-token")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("with token status = %d body = %s", response.Code, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("diagnostics response must not be cached")
	}
}

func TestHandlerRejectsRawTokenWithoutBearerScheme(t *testing.T) {
	handler, err := NewHandler(Config{Token: "stage17-test-token"})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/debug/pprof/goroutine", nil)
	request.Header.Set("Authorization", "stage17-test-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", response.Code)
	}
}

func TestHandlerRejectsEmptyConfiguredToken(t *testing.T) {
	if _, err := NewHandler(Config{}); err == nil {
		t.Fatal("expected empty token to be rejected")
	}
}
