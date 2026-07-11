package kube

import (
	"github.com/gin-gonic/gin"
	"io"
	"strconv"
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
	g := router.Group("/k8s/clusters/:cluster_id")
	g.Use(h.authRequired)
	g.GET("/namespaces/:namespace/pods", rbac.Require(h.permissions, "k8s:read"), h.ListPods)
	g.GET("/namespaces/:namespace/pods/:pod/logs", rbac.Require(h.permissions, "k8s:read"), h.PodLogs)
	g.PATCH("/namespaces/:namespace/deployments/:name/image", rbac.Require(h.permissions, "k8s:write"), h.UpdateImage)
}
func (h *Handler) ListPods(c *gin.Context) {
	clusterID, err := parseID(c.Param("cluster_id"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	limit, _ := strconv.ParseInt(c.DefaultQuery("limit", "100"), 10, 64)
	page, err := h.service.ListPods(c.Request.Context(), clusterID, c.Param("namespace"), c.Query("label_selector"), c.Query("continue"), limit)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, page)
}
func (h *Handler) PodLogs(c *gin.Context) {
	clusterID, err := parseID(c.Param("cluster_id"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	tail, _ := strconv.ParseInt(c.DefaultQuery("tail", "500"), 10, 64)
	stream, err := h.service.StreamPodLogs(c.Request.Context(), clusterID, c.Param("namespace"), c.Param("pod"), c.Query("container"), tail)
	if err != nil {
		_ = c.Error(err)
		return
	}
	defer stream.Close()
	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Status(200)
	_, _ = io.Copy(c.Writer, io.LimitReader(stream, 10<<20))
}
func (h *Handler) UpdateImage(c *gin.Context) {
	clusterID, err := parseID(c.Param("cluster_id"))
	if err != nil {
		_ = c.Error(err)
		return
	}
	var req struct {
		Container string `json:"container" binding:"required"`
		Image     string `json:"image" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid image payload: " + err.Error()))
		return
	}
	item, err := h.service.UpdateDeploymentImage(c.Request.Context(), clusterID, c.Param("namespace"), c.Param("name"), req.Container, req.Image)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, item)
}
func parseID(v string) (uint, error) {
	id, err := strconv.ParseUint(v, 10, 64)
	if err != nil || id == 0 {
		return 0, apperror.BadRequest("invalid cluster id")
	}
	return uint(id), nil
}
