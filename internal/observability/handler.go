package observability

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/pkg/response"
	"vblog-stage1-book-api/internal/rbac"
)

type Handler struct {
	service *Service
	auth    gin.HandlerFunc
	rbac    *rbac.Service
}

func NewHandler(service *Service, auth gin.HandlerFunc, permissions *rbac.Service) *Handler {
	return &Handler{service: service, auth: auth, rbac: permissions}
}

func (h *Handler) RegisterRoutes(router gin.IRouter) {
	group := router.Group("/observability")
	group.Use(h.auth)
	group.GET(
		"/overview",
		rbac.Require(h.rbac, rbac.PermissionObservabilityRead),
		h.Overview,
	)
}

func (h *Handler) Overview(c *gin.Context) {
	response.JSON(c, http.StatusOK, 0, "success", h.service.Overview(c.Request.Context()))
}
