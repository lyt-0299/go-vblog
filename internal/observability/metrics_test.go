package observability

import (
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPMiddlewareUsesRouteTemplate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	metrics := New("vblog", "test")
	router := gin.New()
	router.Use(metrics.Middleware())
	router.GET("/items/:id", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	request := httptest.NewRequest(http.MethodGet, "/items/42", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	value := testutil.ToFloat64(metrics.HTTPRequests.WithLabelValues("GET", "/items/:id", "204"))
	if value != 1 {
		t.Fatalf("counter=%v", value)
	}
}
