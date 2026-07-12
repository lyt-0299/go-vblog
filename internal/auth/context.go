package auth

import (
	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/pkg/apperror"
)

const identityContextKey = "auth_identity"

func SetIdentity(c *gin.Context, identity Identity) {
	// c 是当前请求的 Gin Context；identity 来自 Auth Service.Validate。
	c.Set(identityContextKey, identity)
}

func CurrentIdentity(c *gin.Context) (Identity, error) {
	// value 是 Gin Context 中的 any；类型断言同时防止 key 缺失和错误类型。
	value, exists := c.Get(identityContextKey)
	if !exists {
		return Identity{}, apperror.Unauthorized("current user not found")
	}
	identity, ok := value.(Identity)
	if !ok {
		return Identity{}, apperror.Unauthorized("current user not found")
	}
	return identity, nil
}
