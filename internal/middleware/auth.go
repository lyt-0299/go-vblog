package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/pkg/apperror"
)

func Auth(authService *auth.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		// c 由 Gin 创建；GetHeader 取本次请求的 Authorization 原文。
		token, err := parseBearerToken(c.GetHeader("Authorization"))
		if err != nil {
			_ = c.Error(err)
			c.Abort()
			return
		}

		// authService 是 App 注入的 *auth.Service；Validate 返回当前用户 Identity。
		identity, err := authService.Validate(c.Request.Context(), token)
		if err != nil {
			_ = c.Error(err)
			c.Abort()
			return
		}

		// [auth 包] 把身份写回同一个 Gin Context，后续 Handler 才能读取。
		auth.SetIdentity(c, identity)
		c.Next()
	}
}

func parseBearerToken(header string) (string, error) {
	header = strings.TrimSpace(header)
	if header == "" {
		return "", apperror.Unauthorized("missing authorization header")
	}

	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", apperror.Unauthorized("invalid authorization header")
	}

	token := strings.TrimSpace(parts[1])
	if token == "" {
		return "", apperror.Unauthorized("missing token")
	}
	return token, nil
}
