package release

import (
	"github.com/gin-gonic/gin"
	"strconv"
	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/pkg/apperror"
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
	g := router.Group("/releases")
	g.Use(h.authRequired)
	g.POST("", rbac.Require(h.permissions, "release:apply"), h.Create)
	g.POST("/:id/approve", rbac.Require(h.permissions, "release:approve"), h.Approve)
}
func (h *Handler) Create(c *gin.Context) {
	identity, err := auth.CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	var req CreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid release payload: " + err.Error()))
		return
	}
	item, err := h.service.Create(c.Request.Context(), identity.User.ID, req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Created(c, item)
}
func (h *Handler) Approve(c *gin.Context) {
	identity, err := auth.CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	id64, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id64 == 0 {
		_ = c.Error(apperror.BadRequest("invalid release id"))
		return
	}
	var req ApprovalRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid approval payload: " + err.Error()))
		return
	}
	item, err := h.service.Approve(c.Request.Context(), uint(id64), identity.User.ID, req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, item)
}
