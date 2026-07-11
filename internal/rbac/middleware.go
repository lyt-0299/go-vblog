package rbac

import (
	"context"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/pkg/apperror"
)

type PermissionChecker interface {
	HasPermission(context.Context, uint, string) (bool, error)
}

// Require 返回一个可复用的 Gin 中间件；业务模块只声明权限码，不复制鉴权流程。
func Require(checker PermissionChecker, code string) gin.HandlerFunc {
	return func(c *gin.Context) {
		identity, err := auth.CurrentIdentity(c)
		if err != nil {
			_ = c.Error(err)
			c.Abort()
			return
		}
		allowed, err := checker.HasPermission(c.Request.Context(), identity.User.ID, code)
		if err != nil {
			_ = c.Error(err)
			c.Abort()
			return
		}
		if !allowed {
			_ = c.Error(apperror.Forbidden("permission denied: " + code))
			c.Abort()
			return
		}
		c.Next()
	}
}
