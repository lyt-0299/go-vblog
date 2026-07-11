package job

import (
	"github.com/gin-gonic/gin"
	"net/http"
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
	g := router.Group("/jobs/runs")
	g.Use(h.authRequired, rbac.Require(h.permissions, "job:run"))
	g.POST("", h.Submit)
	g.GET("/:id", h.Get)
	g.POST("/:id/cancel", h.Cancel)
	g.GET("/:id/logs", h.Logs)
}
func (h *Handler) Submit(c *gin.Context) {
	identity, err := auth.CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	var req SubmitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid job payload: " + err.Error()))
		return
	}
	run, created, err := h.service.Submit(c.Request.Context(), identity.User.ID, c.GetHeader("Idempotency-Key"), req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	c.JSON(status, gin.H{"code": 0, "message": "ok", "data": run})
}
func (h *Handler) Get(c *gin.Context) {
	id, err := parseID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	run, err := h.service.Get(c.Request.Context(), id)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, run)
}
func (h *Handler) Cancel(c *gin.Context) {
	id, err := parseID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	if err := h.service.Cancel(c.Request.Context(), id); err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, gin.H{"cancel_requested": true})
}
func (h *Handler) Logs(c *gin.Context) {
	id, err := parseID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	after, _ := strconv.ParseUint(c.Query("after_seq"), 10, 64)
	items, err := h.service.Logs(c.Request.Context(), id, after)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, items)
}
func parseID(v string) (uint, error) {
	id, err := strconv.ParseUint(v, 10, 64)
	if err != nil || id == 0 {
		return 0, apperror.BadRequest("invalid id")
	}
	return uint(id), nil
}
