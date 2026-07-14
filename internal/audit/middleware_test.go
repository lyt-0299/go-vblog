package audit

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMiddlewareRecordsRecoveredPanicAndTrustedClientIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := NewRecorder(newRecorderRepository(), discardLogger(), 1)
	resolver := NewClientIPResolver([]netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")})
	router := gin.New()
	router.Use(Middleware(recorder, resolver), gin.Recovery())
	router.POST("/panic", func(*gin.Context) { panic("boom") })

	request := httptest.NewRequest(http.MethodPost, "/panic", nil)
	request.RemoteAddr = "10.0.0.8:443"
	request.Header.Set("X-Forwarded-For", "203.0.113.7")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d", response.Code)
	}
	event := <-recorder.queue
	if event.Success || event.StatusCode != http.StatusInternalServerError || event.Failure != "internal_error" {
		t.Fatalf("event=%#v", event)
	}
	if event.IP != "203.0.113.7" {
		t.Fatalf("client IP=%q", event.IP)
	}
}

func TestMiddlewareRecordsProtectedReads(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := NewRecorder(newRecorderRepository(), discardLogger(), 1)
	router := gin.New()
	router.Use(Middleware(recorder, NewClientIPResolver(nil)))
	router.GET("/audit/events", func(c *gin.Context) { c.Status(http.StatusForbidden) })

	request := httptest.NewRequest(http.MethodGet, "/audit/events", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	event := <-recorder.queue
	if event.Success || event.StatusCode != http.StatusForbidden || event.Action != "GET /audit/events" {
		t.Fatalf("event=%#v", event)
	}
}
