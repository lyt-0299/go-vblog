package auth

import (
	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/pkg/apperror"
)

const identityContextKey = "auth_identity"

func SetIdentity(c *gin.Context, identity Identity) {
	c.Set(identityContextKey, identity)
}

func CurrentIdentity(c *gin.Context) (Identity, error) {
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
