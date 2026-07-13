package cmdb

import (
	"context"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/requestid"
	"vblog-stage1-book-api/internal/pkg/response"
	"vblog-stage1-book-api/internal/rbac"
)

type Handler struct {
	service      *Service
	authRequired gin.HandlerFunc
	permissions  AuthorizationChecker
}

type AuthorizationChecker interface {
	rbac.PermissionChecker
	Decide(context.Context, uint, string, string) (rbac.DecisionResponse, error)
}

func NewHandler(service *Service, authRequired gin.HandlerFunc, permissions AuthorizationChecker) *Handler {
	return &Handler{service: service, authRequired: authRequired, permissions: permissions}
}

func (h *Handler) RegisterRoutes(router gin.IRouter) {
	hosts := router.Group("/cmdb/hosts")
	hosts.Use(h.authRequired)
	{
		hosts.GET("", rbac.Require(h.permissions, "cmdb:host:list"), h.List)
		hosts.POST("", rbac.Require(h.permissions, "cmdb:host:write"), h.Create)
		hosts.POST("/imports", rbac.Require(h.permissions, "cmdb:host:write"), h.Import)
		hosts.PATCH("/:id", rbac.Require(h.permissions, "cmdb:host:write"), h.Update)
	}
}

func (h *Handler) Import(c *gin.Context) {
	identity, err := auth.CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	decision, err := h.permissions.Decide(c.Request.Context(), identity.User.ID, "cmdb:host:write", "environment")
	if err != nil {
		_ = c.Error(err)
		return
	}

	// MaxBytesReader 在 multipart 解析前限制整个请求体，避免超大上传占满内存或临时磁盘。
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 5<<20)
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		_ = c.Error(apperror.BadRequest("csv file is required"))
		return
	}
	defer file.Close()
	if strings.ToLower(filepath.Ext(header.Filename)) != ".csv" {
		_ = c.Error(apperror.BadRequest("only csv files are supported"))
		return
	}

	result, err := h.service.ImportHosts(c.Request.Context(), file, decision.Scope)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, result)
}

func (h *Handler) Create(c *gin.Context) {
	identity, err := auth.CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	var req CreateHostRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid host payload: " + err.Error()))
		return
	}
	decision, err := h.permissions.Decide(c.Request.Context(), identity.User.ID, "cmdb:host:write", "environment")
	if err != nil {
		_ = c.Error(err)
		return
	}
	item, err := h.service.CreateHost(c.Request.Context(), req, decision.Scope)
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
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	decision, err := h.permissions.Decide(c.Request.Context(), identity.User.ID, "cmdb:host:list", "environment")
	if err != nil {
		_ = c.Error(err)
		return
	}
	items, err := h.service.ListHosts(c.Request.Context(), c.Query("keyword"), c.Query("status"), page, size, decision.Scope)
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
	decision, err := h.permissions.Decide(c.Request.Context(), identity.User.ID, "cmdb:host:write", "environment")
	if err != nil {
		_ = c.Error(err)
		return
	}
	item, err := h.service.UpdateHost(c.Request.Context(), uint(id64), identity.User.ID, c.GetString(requestid.ContextKey), req, decision.Scope)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, item)
}
