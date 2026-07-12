package auth

import (
	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/response"
)

type Handler struct {
	// authService 由路由装配时注入；Handler 不直接访问 User/Token Repository。
	authService *Service
}

func RegisterRoutes(group *gin.RouterGroup, authService *Service, authRequired gin.HandlerFunc) {
	// group 是 /api/v1 路由组；authRequired 是 middleware.Auth 返回的 gin.HandlerFunc。
	h := &Handler{authService: authService}

	authGroup := group.Group("/auth")
	{
		authGroup.POST("/login", h.Login)
		authGroup.POST("/refresh", h.Refresh)

		protected := authGroup.Group("")
		protected.Use(authRequired)
		{
			protected.POST("/logout", h.Logout)
			protected.GET("/profile", h.Profile)
		}
	}
}

func (h *Handler) Login(c *gin.Context) {
	// c 由 Gin 为本次请求创建；req 接收登录 JSON Body。
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid login payload: " + err.Error()))
		return
	}

	// Request.Context() 把客户端取消传给 Service；result 是 TokenResponse。
	result, err := h.authService.Login(c.Request.Context(), req)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, result)
}

func (h *Handler) Logout(c *gin.Context) {
	// identity 由认证中间件写入当前 Gin Context，不从客户端 JSON 获取。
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
