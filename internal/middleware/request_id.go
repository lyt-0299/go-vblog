package middleware

import (
	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/pkg/requestid"
)

func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader("X-Request-ID")
		if id == "" {
			id = requestid.New()
		}
		c.Set(requestid.ContextKey, id)
		c.Header("X-Request-ID", id)
		c.Next()
	}
}
