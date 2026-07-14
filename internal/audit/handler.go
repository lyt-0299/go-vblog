package audit

import (
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/requestid"
	"vblog-stage1-book-api/internal/pkg/response"
	"vblog-stage1-book-api/internal/rbac"
)

const maxQueryRange = 31 * 24 * time.Hour
const maxQueryPage = 100000

type Handler struct {
	reader       EventReader
	authRequired gin.HandlerFunc
	permissions  rbac.PermissionChecker
	log          *slog.Logger
}

func NewHandler(reader EventReader, authRequired gin.HandlerFunc, permissions rbac.PermissionChecker, log *slog.Logger) *Handler {
	return &Handler{reader: reader, authRequired: authRequired, permissions: permissions, log: log}
}

func (h *Handler) RegisterRoutes(router gin.IRouter) {
	group := router.Group("/audit/events")
	group.Use(h.authRequired, rbac.Require(h.permissions, "audit:event:list"))
	group.GET("", h.List)
}

func (h *Handler) List(c *gin.Context) {
	page, err := positiveInt(c.Query("page"), "page", 1)
	if err != nil {
		h.fail(c, err)
		return
	}
	if page > maxQueryPage {
		h.fail(c, apperror.BadRequest("page must not exceed 100000"))
		return
	}
	size, err := positiveInt(c.Query("page_size"), "page_size", 20)
	if err != nil {
		h.fail(c, err)
		return
	}
	if size > 100 {
		h.fail(c, apperror.BadRequest("page_size must not exceed 100"))
		return
	}
	actorID, err := optionalUint(c.Query("actor_id"), "actor_id")
	if err != nil {
		h.fail(c, err)
		return
	}
	start, end, err := parseRange(c.Query("start_at"), c.Query("end_at"), time.Now().UTC())
	if err != nil {
		h.fail(c, err)
		return
	}
	resourceType := strings.TrimSpace(c.Query("resource_type"))
	action := strings.TrimSpace(c.Query("action"))
	if len(resourceType) > 64 || len(action) > 128 {
		h.fail(c, apperror.BadRequest("audit filter is too long"))
		return
	}

	items, total, err := h.reader.List(c.Request.Context(), Filter{
		ActorID: actorID, ResourceType: resourceType, Action: action,
		Start: start, End: end, Page: page, Size: size,
	})
	if err != nil {
		h.log.Error("list audit events failed",
			"request_id", c.GetString(requestid.ContextKey), "error", err)
		_ = c.Error(apperror.Internal("list audit events failed"))
		return
	}
	if items == nil {
		items = []Event{}
	}
	response.Success(c, gin.H{"items": items, "total": total, "page": page, "page_size": size})
}

func (h *Handler) fail(c *gin.Context, err error) { _ = c.Error(err) }

func positiveInt(value, name string, fallback int) (int, error) {
	if strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		return 0, apperror.BadRequest(name + " must be a positive integer")
	}
	return parsed, nil
}

func optionalUint(value, name string) (uint, error) {
	if strings.TrimSpace(value) == "" {
		return 0, nil
	}
	parsed, err := strconv.ParseUint(value, 10, strconv.IntSize)
	if err != nil || parsed == 0 {
		return 0, apperror.BadRequest(name + " must be a positive integer")
	}
	return uint(parsed), nil
}

func parseRange(startValue, endValue string, now time.Time) (time.Time, time.Time, error) {
	start, err := parseTime(startValue)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	end, err := parseTime(endValue)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	switch {
	case start.IsZero() && end.IsZero():
		end, start = now, now.Add(-24*time.Hour)
	case start.IsZero():
		start = end.Add(-24 * time.Hour)
	case end.IsZero():
		end = now
	}
	if start.After(end) {
		return time.Time{}, time.Time{}, apperror.BadRequest("start_at must not be after end_at")
	}
	if end.Sub(start) > maxQueryRange {
		return time.Time{}, time.Time{}, apperror.BadRequest("audit time range exceeds 31 days")
	}
	return start.UTC(), end.UTC(), nil
}

func parseTime(value string) (time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, apperror.BadRequest("time must be RFC3339")
	}
	return parsed, nil
}
