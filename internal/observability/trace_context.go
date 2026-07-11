package observability

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"regexp"

	"github.com/gin-gonic/gin"
)

const TraceparentHeader = "traceparent"

var traceparentPattern = regexp.MustCompile(`^00-[0-9a-f]{32}-[0-9a-f]{16}-0[01]$`)

type traceparentKey struct{}

func TraceContextMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		value := c.GetHeader(TraceparentHeader)
		if !traceparentPattern.MatchString(value) {
			value = newTraceparent()
		}
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), traceparentKey{}, value))
		c.Header(TraceparentHeader, value)
		c.Next()
	}
}

func InjectTraceContext(ctx context.Context, request *http.Request) {
	if value, ok := ctx.Value(traceparentKey{}).(string); ok && traceparentPattern.MatchString(value) {
		request.Header.Set(TraceparentHeader, value)
	}
}

func TraceparentFromContext(ctx context.Context) string {
	value, _ := ctx.Value(traceparentKey{}).(string)
	return value
}

func newTraceparent() string {
	traceID := make([]byte, 16)
	spanID := make([]byte, 8)
	if _, err := rand.Read(traceID); err != nil {
		return ""
	}
	if _, err := rand.Read(spanID); err != nil {
		return ""
	}
	return "00-" + hex.EncodeToString(traceID) + "-" + hex.EncodeToString(spanID) + "-01"
}
