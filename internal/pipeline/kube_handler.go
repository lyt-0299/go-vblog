package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/response"
	"vblog-stage1-book-api/internal/rbac"
)

const maxKubeUpdateBodyBytes int64 = 16 << 10

type KubeHandler struct {
	client       KubeClient
	authRequired gin.HandlerFunc
	permissions  rbac.PermissionChecker
	log          *slog.Logger
}

func NewKubeHandler(
	client KubeClient,
	authRequired gin.HandlerFunc,
	permissions rbac.PermissionChecker,
	logger *slog.Logger,
) *KubeHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &KubeHandler{client: client, authRequired: authRequired, permissions: permissions, log: logger}
}

func (h *KubeHandler) RegisterRoutes(router gin.IRouter) {
	kubeRoutes := router.Group("/kube")
	kubeRoutes.Use(h.authRequired)
	{
		kubeRoutes.GET("/namespaces/:namespace/deployments",
			rbac.Require(h.permissions, rbac.PermissionK8sDeploymentList), h.ListDeployments)
		kubeRoutes.PATCH("/namespaces/:namespace/deployments/:name/image",
			rbac.Require(h.permissions, rbac.PermissionK8sDeploymentPatch), h.UpdateImage)
	}
}

func (h *KubeHandler) ListDeployments(c *gin.Context) {
	identity, err := outboundIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	namespace, err := safeKubePathSegment(c.Param("namespace"), "namespace")
	if err != nil {
		_ = c.Error(apperror.BadRequest(err.Error()))
		return
	}
	limit, err := kubeLimit(c.Query("limit"))
	if err != nil {
		_ = c.Error(apperror.BadRequest("limit must be between 1 and 200"))
		return
	}
	selector := strings.TrimSpace(c.Query("label_selector"))
	continueToken := c.Query("continue")
	if len(selector) > 256 || len(continueToken) > 2048 {
		_ = c.Error(apperror.BadRequest("kubernetes query is too long"))
		return
	}
	page, err := h.client.ListDeployments(c.Request.Context(), identity, ListDeploymentsQuery{
		Namespace: namespace, LabelSelector: selector, Limit: limit, Continue: continueToken,
	})
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, page)
}

func (h *KubeHandler) UpdateImage(c *gin.Context) {
	identity, err := outboundIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	namespace, err := safeKubePathSegment(c.Param("namespace"), "namespace")
	if err != nil {
		_ = c.Error(apperror.BadRequest(err.Error()))
		return
	}
	name, err := safeKubePathSegment(c.Param("name"), "deployment name")
	if err != nil {
		_ = c.Error(apperror.BadRequest(err.Error()))
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxKubeUpdateBodyBytes)
	input := UpdateDeploymentImageInput{Namespace: namespace, Name: name}
	if err := decodeKubeJSON(c.Request.Body, &input); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			_ = c.Error(apperror.New(http.StatusRequestEntityTooLarge, 41300, "kubernetes payload is too large"))
			return
		}
		_ = c.Error(apperror.BadRequest("invalid deployment image payload"))
		return
	}
	if strings.TrimSpace(input.Container) == "" || len(input.Container) > 63 ||
		strings.TrimSpace(input.Image) == "" || len(input.Image) > 512 {
		_ = c.Error(apperror.BadRequest("invalid deployment image payload"))
		return
	}
	result, err := h.client.UpdateDeploymentImage(c.Request.Context(), identity, input)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, result)
}

func decodeKubeJSON(body io.Reader, target any) error {
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple json values")
		}
		return err
	}
	return nil
}

func kubeLimit(raw string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 100, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 1 || value > 200 {
		return 0, errors.New("invalid limit")
	}
	return value, nil
}

func (h *KubeHandler) fail(c *gin.Context, err error) {
	failPipelineRequest(c, h.log, err, toKubeAppError)
}

func toKubeAppError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrTimeout) {
		return apperror.New(http.StatusGatewayTimeout, 50400, "kubernetes request timed out")
	}
	if errors.Is(err, ErrUnavailable) || errors.Is(err, ErrBadResponse) {
		return apperror.New(http.StatusBadGateway, 50200, "kubernetes service unavailable")
	}
	var remote *RemoteError
	if !errors.As(err, &remote) {
		return apperror.Internal("kubernetes request failed")
	}
	switch remote.Status {
	case http.StatusBadRequest:
		return apperror.BadRequest(safeRemoteMessage(remote, "invalid kubernetes request"))
	case http.StatusNotFound:
		return apperror.NotFound("kubernetes resource not found")
	case http.StatusGone:
		return apperror.New(http.StatusGone, 41000, "kubernetes list snapshot expired; refresh the list")
	case http.StatusConflict:
		return apperror.Conflict("kubernetes resource changed concurrently")
	case http.StatusGatewayTimeout:
		return apperror.New(http.StatusGatewayTimeout, 50400, "kubernetes request timed out")
	case http.StatusUnauthorized, http.StatusForbidden:
		return apperror.New(http.StatusBadGateway, 50200, "pipeline authorization contract failed")
	default:
		return apperror.New(http.StatusBadGateway, 50200, "kubernetes service unavailable")
	}
}
