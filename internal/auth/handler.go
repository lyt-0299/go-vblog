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

func NewHandler(authService *Service, authRequired gin.HandlerFunc) *Handler {
	return &Handler{authService: authService, authRequired: authRequired}
}

func (h *Handler) RegisterRoutes(router gin.IRouter) {
	authGroup := router.Group("/auth")
	{
		authGroup.POST("/login", h.Login)
		authGroup.POST("/refresh", h.Refresh)

		protected := authGroup.Group("")
		protected.Use(h.authRequired)
		{
			protected.POST("/logout", h.Logout)
			protected.GET("/profile", h.Profile)
		}
	}
}

func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid login payload: " + err.Error()))
		return
	}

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
