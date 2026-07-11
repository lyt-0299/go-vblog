package cmdb

import (
	"github.com/gin-gonic/gin"
	"strconv"
	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/requestid"
	"vblog-stage1-book-api/internal/pkg/response"
	"vblog-stage1-book-api/internal/rbac"
)

type Handler struct {
	service      *Service
	authRequired gin.HandlerFunc
	permissions  rbac.PermissionChecker
}

func NewHandler(service *Service, authRequired gin.HandlerFunc, permissions rbac.PermissionChecker) *Handler {
	return &Handler{service: service, authRequired: authRequired, permissions: permissions}
}

func (h *Handler) RegisterRoutes(router gin.IRouter) {
	hosts := router.Group("/cmdb/hosts")
	hosts.Use(h.authRequired)
	{
		hosts.GET("", rbac.Require(h.permissions, "cmdb:host:list"), h.List)
		hosts.POST("", rbac.Require(h.permissions, "cmdb:host:write"), h.Create)
		hosts.PATCH("/:id", rbac.Require(h.permissions, "cmdb:host:write"), h.Update)
	}
}

func (h *Handler) Create(c *gin.Context) {
	var req CreateHostRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid host payload: " + err.Error()))
		return
	}
	item, err := h.service.CreateHost(c.Request.Context(), req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Created(c, item)
}

func (h *Handler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	items, err := h.service.ListHosts(c.Request.Context(), c.Query("keyword"), c.Query("status"), page, size)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) Update(c *gin.Context) {
	identity, err := auth.CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	id64, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id64 == 0 {
		_ = c.Error(apperror.BadRequest("invalid id"))
		return
	}
	var req UpdateHostRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid host payload: " + err.Error()))
		return
	}
	item, err := h.service.UpdateHost(c.Request.Context(), uint(id64), identity.User.ID, c.GetString(requestid.ContextKey), req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, item)
}
