package auth

import (
	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/response"
)

type Handler struct {
	authService  *Service
	authRequired gin.HandlerFunc
}

// NewHandler 注入 Auth Service 和受保护路由使用的认证中间件。
func NewHandler(authService *Service, authRequired gin.HandlerFunc) *Handler {
	return &Handler{authService: authService, authRequired: authRequired}
}

// RegisterRoutes 分别挂载公开认证接口和需要登录的接口。
func (h *Handler) RegisterRoutes(router gin.IRouter) {
	authGroup := router.Group("/auth")
	{
		authGroup.POST("/login", h.Login)
		authGroup.POST("/refresh", h.Refresh)

		protected := authGroup.Group("")
		protected.Use(h.authRequired)
		{
			protected.POST("/logout", h.Logout)
			protected.POST("/logout-all", h.LogoutAll)
			protected.GET("/profile", h.Profile)
		}
	}
}

func (h *Handler) LogoutAll(c *gin.Context) {
	identity, err := CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	if err := h.authService.LogoutAll(c.Request.Context(), identity.User.ID); err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, gin.H{"logged_out_all_devices": true})
}

func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid login payload: " + err.Error()))
		return
	}
	// Gin derives ClientIP from the peer and configured trusted proxies. Do not trust a raw body/header field here.
	req.ClientIP = c.ClientIP()

	result, err := h.authService.Login(c.Request.Context(), req)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, result)
}

func (h *Handler) Logout(c *gin.Context) {
	identity, err := CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}

	if err := h.authService.Logout(c.Request.Context(), identity.AccessToken); err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, gin.H{"logged_out": true})
}

func (h *Handler) Profile(c *gin.Context) {
	identity, err := CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, identity.User)
}

func (h *Handler) Refresh(c *gin.Context) {
	var req RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid refresh payload: " + err.Error()))
		return
	}

	result, err := h.authService.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, result)
}
