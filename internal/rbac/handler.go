package rbac

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/response"
)

type Handler struct {
	service      *Service
	authRequired gin.HandlerFunc
}

func NewHandler(service *Service, authRequired gin.HandlerFunc) *Handler {
	return &Handler{service: service, authRequired: authRequired}
}

func (h *Handler) RegisterRoutes(router gin.IRouter) {
	group := router.Group("/rbac")
	group.Use(h.authRequired)
	{
		group.GET("/me/permissions", h.MyPermissions)
		group.GET("/permissions", h.require("rbac:role:list"), h.ListPermissions)
		group.GET("/roles", h.require("rbac:role:list"), h.ListRoles)
		group.POST("/roles", h.require("rbac:role:create"), h.CreateRole)
		group.PUT("/roles/:id/permissions", h.require("rbac:role:grant"), h.ReplaceRolePermissions)
		group.PUT("/users/:id/roles", h.require("rbac:user:grant"), h.ReplaceUserRoles)
	}
}

func (h *Handler) require(code string) gin.HandlerFunc {
	return func(c *gin.Context) {
		identity, err := auth.CurrentIdentity(c)
		if err != nil {
			_ = c.Error(err)
			c.Abort()
			return
		}
		allowed, err := h.service.HasPermission(c.Request.Context(), identity.User.ID, code)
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

func (h *Handler) MyPermissions(c *gin.Context) {
	identity, err := auth.CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	codes, err := h.service.PermissionCodes(c.Request.Context(), identity.User.ID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, PermissionSetResponse{Codes: codes})
}

func (h *Handler) ListPermissions(c *gin.Context) {
	items, err := h.service.ListPermissions(c.Request.Context())
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) ListRoles(c *gin.Context) {
	items, err := h.service.ListRoles(c.Request.Context())
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) CreateRole(c *gin.Context) {
	var req CreateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid role payload: " + err.Error()))
		return
	}
	item, err := h.service.CreateRole(c.Request.Context(), req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Created(c, item)
}

func (h *Handler) ReplaceRolePermissions(c *gin.Context) {
	id, err := parseID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	var req ReplaceRolePermissionsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid permission payload: " + err.Error()))
		return
	}
	if err := h.service.ReplaceRolePermissions(c.Request.Context(), id, req.PermissionIDs); err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, gin.H{"updated": true})
}

func (h *Handler) ReplaceUserRoles(c *gin.Context) {
	id, err := parseID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	var req ReplaceUserRolesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid role payload: " + err.Error()))
		return
	}
	if err := h.service.ReplaceUserRoles(c.Request.Context(), id, req.RoleIDs); err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, gin.H{"updated": true})
}

func parseID(value string) (uint, error) {
	id, err := strconv.ParseUint(value, 10, 64)
	if err != nil || id == 0 {
		return 0, apperror.BadRequest("invalid id")
	}
	return uint(id), nil
}
