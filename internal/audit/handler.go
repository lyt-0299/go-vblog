package audit

import (
	"github.com/gin-gonic/gin"
	"strconv"
	"time"
	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/response"
	"vblog-stage1-book-api/internal/rbac"
)

type Handler struct {
	repo         Repository
	authRequired gin.HandlerFunc
	permissions  rbac.PermissionChecker
}

func NewHandler(repo Repository, authRequired gin.HandlerFunc, permissions rbac.PermissionChecker) *Handler {
	return &Handler{repo: repo, authRequired: authRequired, permissions: permissions}
}
func (h *Handler) RegisterRoutes(router gin.IRouter) {
	group := router.Group("/audit/events")
	group.Use(h.authRequired, rbac.Require(h.permissions, "audit:event:list"))
	group.GET("", h.List)
}
func (h *Handler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	actorID64, _ := strconv.ParseUint(c.Query("actor_id"), 10, 64)
	start, err := parseTime(c.Query("start_at"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	end, err := parseTime(c.Query("end_at"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	if !start.IsZero() && !end.IsZero() && end.Sub(start) > 31*24*time.Hour {
		_ = c.Error(apperror.BadRequest("audit time range exceeds 31 days"))
		return
	}
	items, total, err := h.repo.List(c.Request.Context(), Filter{ActorID: uint(actorID64), ResourceType: c.Query("resource_type"), Action: c.Query("action"), Start: start, End: end, Page: page, Size: size})
	if err != nil {
		_ = c.Error(apperror.Internal("list audit events failed"))
		return
	}
	response.Success(c, gin.H{"items": items, "total": total, "page": page, "page_size": size})
}
func parseTime(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, apperror.BadRequest("time must be RFC3339")
	}
	return parsed, nil
}
