package observability

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestHTTPMiddlewareUsesRouteTemplate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	metrics, err := New("vblog", "test", func() uint64 { return 0 })
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(metrics.Middleware())
	router.GET("/items/:id", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	router.ServeHTTP(
		httptest.NewRecorder(),
		httptest.NewRequest(http.MethodGet, "/items/42", nil),
	)

	got := testutil.ToFloat64(
		metrics.HTTPRequests.WithLabelValues("GET", "/items/:id", "204"),
	)
	if got != 1 {
		t.Fatalf("counter=%v", got)
	}
}

func TestMetricsScrapeIsNotCountedAsBusinessTraffic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	metrics, err := New("vblog", "test", func() uint64 { return 2 })
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(metrics.Middleware())
	router.GET("/metrics", gin.WrapH(metrics.Handler()))

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d", response.Code)
	}
	if strings.Contains(response.Body.String(), `route="/metrics"`) {
		t.Fatalf("scrape was counted as business traffic:\n%s", response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "vblog_audit_dropped_total 2") {
		t.Fatalf("counter func missing:\n%s", response.Body.String())
	}
}

func TestMetricsRejectNilDroppedFunction(t *testing.T) {
	if _, err := New("vblog", "test", nil); err == nil {
		t.Fatal("expected nil dropped function to be rejected")
	}
}

func TestUnmatchedRequestsShareOneBoundedRouteLabel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	metrics, err := New("vblog", "test", func() uint64 { return 0 })
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(metrics.Middleware())
	for _, path := range []string{"/scan/one", "/scan/two"} {
		router.ServeHTTP(
			httptest.NewRecorder(),
			httptest.NewRequest(http.MethodGet, path, nil),
		)
	}

	response := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(
		response,
		httptest.NewRequest(http.MethodGet, "/metrics", nil),
	)
	body := response.Body.String()
	if !strings.Contains(
		body,
		`vblog_http_requests_total{method="GET",route="unmatched",status="404"} 2`,
	) {
		t.Fatalf("bounded unmatched metric missing:\n%s", body)
	}
	if strings.Contains(body, "/scan/one") || strings.Contains(body, "/scan/two") {
		t.Fatalf("raw URL leaked into metric labels:\n%s", body)
	}
}
