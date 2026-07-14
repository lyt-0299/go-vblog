package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequestIDAcceptsOnlyValidatedUpstreamValue(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name        string
		incoming    string
		want        string
		wantRebuilt bool
	}{
		{name: "validated gateway id", incoming: "  gateway-42:api.v1  ", want: "gateway-42:api.v1"},
		{name: "empty id", wantRebuilt: true},
		{name: "unsupported character", incoming: "bad/request-id", wantRebuilt: true},
		{name: "too long", incoming: strings.Repeat("a", maxIncomingRequestIDLength+1), wantRebuilt: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := gin.New()
			router.Use(RequestID())
			router.GET("/", func(c *gin.Context) { c.Status(http.StatusNoContent) })

			request := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.incoming != "" {
				request.Header.Set("X-Request-ID", tt.incoming)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			got := response.Header().Get("X-Request-ID")
			if tt.wantRebuilt {
				if got == "" || got == strings.TrimSpace(tt.incoming) {
					t.Fatalf("request id=%q was not safely rebuilt", got)
				}
				return
			}
			if got != tt.want {
				t.Fatalf("request id=%q want=%q", got, tt.want)
			}
		})
	}
}
