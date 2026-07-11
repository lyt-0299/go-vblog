package blog

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/response"
)

type Handler struct {
	blogService  *Service
	authRequired gin.HandlerFunc
}

// NewHandler 注入 Blog Service 和整组 Blog API 使用的认证中间件。
func NewHandler(blogService *Service, authRequired gin.HandlerFunc) *Handler {
	return &Handler{blogService: blogService, authRequired: authRequired}
}

// RegisterRoutes 把受认证保护的 Blog CRUD 挂载到版本路由组。
func (h *Handler) RegisterRoutes(router gin.IRouter) {
	blogs := router.Group("/blogs")
	// Blog 的读取也涉及草稿可见性，所以本阶段所有路由统一先认证。
	blogs.Use(h.authRequired)
	{
		blogs.POST("", h.Create)
		blogs.GET("", h.List)
		blogs.GET("/:id", h.Get)
		blogs.PUT("/:id", h.Update)
		blogs.PATCH("/:id", h.Patch)
		blogs.DELETE("/:id", h.Delete)
	}
}

func (h *Handler) Create(c *gin.Context) {
	// identity 由认证中间件写入 Gin Context，是当前操作者的可信来源。
	identity, err := auth.CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}

	var req CreateBlogRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid blog payload: " + err.Error()))
		return
	}

	// Request.Context 把客户端取消和服务端超时继续传给 Service 与数据库。
	item, err := h.blogService.Create(c.Request.Context(), identity.User.ID, req)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response.Created(c, item)
}

func (h *Handler) List(c *gin.Context) {
	identity, err := auth.CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}

	var req QueryBlogRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid blog query: " + err.Error()))
		return
	}

	items, err := h.blogService.List(c.Request.Context(), identity.User.ID, req)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, items)
}

func (h *Handler) Get(c *gin.Context) {
	identity, err := auth.CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	id, err := parseID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}

	item, err := h.blogService.Get(c.Request.Context(), identity.User.ID, id)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, item)
}

func (h *Handler) Update(c *gin.Context) {
	identity, err := auth.CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	id, err := parseID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}

	var req UpdateBlogRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid blog payload: " + err.Error()))
		return
	}

	item, err := h.blogService.Update(c.Request.Context(), identity.User.ID, id, req)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, item)
}

func (h *Handler) Patch(c *gin.Context) {
	identity, err := auth.CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	id, err := parseID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}

	var req PatchBlogRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid blog payload: " + err.Error()))
		return
	}

	item, err := h.blogService.Patch(c.Request.Context(), identity.User.ID, id, req)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, item)
}

func (h *Handler) Delete(c *gin.Context) {
	identity, err := auth.CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	id, err := parseID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}

	if err := h.blogService.Delete(c.Request.Context(), identity.User.ID, id); err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, gin.H{"deleted": true})
}

func parseID(value string) (uint, error) {
	id, err := strconv.ParseUint(value, 10, 64)
	if err != nil || id == 0 {
		return 0, apperror.BadRequest("invalid id")
	}
	return uint(id), nil
}
