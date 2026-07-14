package pipeline

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/requestid"
	"vblog-stage1-book-api/internal/pkg/response"
	"vblog-stage1-book-api/internal/rbac"
)

const (
	maxSubmitJobBodyBytes     int64 = 16 << 10
	statusClientClosedRequest       = 499
)

type Handler struct {
	client       JobClient
	authRequired gin.HandlerFunc
	permissions  rbac.PermissionChecker
	log          *slog.Logger
}

func NewHandler(
	client JobClient,
	authRequired gin.HandlerFunc,
	permissions rbac.PermissionChecker,
	logger *slog.Logger,
) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{client: client, authRequired: authRequired, permissions: permissions, log: logger}
}

func (h *Handler) RegisterRoutes(router gin.IRouter) {
	jobs := router.Group("/jobs")
	jobs.Use(h.authRequired)
	{
		jobs.GET("", rbac.Require(h.permissions, rbac.PermissionJobRead), h.List)
		jobs.GET("/:id", rbac.Require(h.permissions, rbac.PermissionJobRead), h.Get)
		jobs.POST("", rbac.Require(h.permissions, rbac.PermissionJobSubmit), h.Submit)
	}
}

func (h *Handler) Submit(c *gin.Context) {
	identity, err := outboundIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSubmitJobBodyBytes)
	var input SubmitJobInput
	if err := c.ShouldBindJSON(&input); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			_ = c.Error(apperror.New(http.StatusRequestEntityTooLarge, 41300, "job payload is too large"))
			return
		}
		_ = c.Error(apperror.BadRequest("invalid job payload: " + err.Error()))
		return
	}
	item, err := h.client.SubmitJob(c.Request.Context(), identity, input)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.JSON(c, http.StatusAccepted, 0, "accepted", item)
}

func (h *Handler) Get(c *gin.Context) {
	identity, err := outboundIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	id64, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id64 == 0 {
		_ = c.Error(apperror.BadRequest("invalid job id"))
		return
	}
	item, err := h.client.GetJob(c.Request.Context(), identity, uint(id64))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) List(c *gin.Context) {
	identity, err := outboundIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	page, err := positiveQuery(c.Query("page"), 1, 1_000_000)
	if err != nil {
		_ = c.Error(apperror.BadRequest("page must be a positive integer"))
		return
	}
	pageSize, err := positiveQuery(c.Query("page_size"), 20, 100)
	if err != nil {
		_ = c.Error(apperror.BadRequest("page_size must be between 1 and 100"))
		return
	}
	items, err := h.client.ListJobs(c.Request.Context(), identity, ListJobsQuery{
		Status: strings.TrimSpace(c.Query("status")), Page: page, PageSize: pageSize,
	})
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func outboundIdentity(c *gin.Context) (Identity, error) {
	current, err := auth.CurrentIdentity(c)
	if err != nil {
		return Identity{}, err
	}
	requestID := strings.TrimSpace(c.GetString(requestid.ContextKey))
	if requestID == "" {
		return Identity{}, apperror.Internal("request id is missing")
	}
	return Identity{UserID: current.User.ID, RequestID: requestID}, nil
}

func positiveQuery(raw string, fallback, maximum int) (int, error) {
	if strings.TrimSpace(raw) == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || value < 1 || maximum > 0 && value > maximum {
		return 0, fmt.Errorf("invalid positive integer")
	}
	return value, nil
}

func (h *Handler) fail(c *gin.Context, err error) {
	failPipelineRequest(c, h.log, err, toAppError)
}

func failPipelineRequest(c *gin.Context, logger *slog.Logger, err error, mapError func(error) error) {
	if errors.Is(err, context.Canceled) {
		// 客户端断开后仍标记一个非成功状态，让外层审计不会把取消误记为 200。
		logger.Info("pipeline request canceled", "request_id", c.GetString(requestid.ContextKey))
		_ = c.Error(apperror.New(statusClientClosedRequest, 49900, "request canceled"))
		return
	}
	localRequestID := c.GetString(requestid.ContextKey)
	attrs := []any{"request_id", localRequestID, "error", err}
	var remote *RemoteError
	if errors.As(err, &remote) && remote.RequestID != "" {
		attrs = append(attrs, "pipeline_request_id", remote.RequestID)
	}
	logger.Warn("pipeline request failed", attrs...)
	_ = c.Error(mapError(err))
}

func toAppError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrTimeout) {
		return apperror.New(http.StatusGatewayTimeout, 50400, "pipeline request timed out")
	}
	if errors.Is(err, ErrUnavailable) || errors.Is(err, ErrBadResponse) {
		return apperror.New(http.StatusBadGateway, 50200, "pipeline service unavailable")
	}
	var remote *RemoteError
	if !errors.As(err, &remote) {
		return apperror.Internal("pipeline request failed")
	}
	switch remote.Status {
	case http.StatusBadRequest:
		return apperror.BadRequest(safeRemoteMessage(remote, "invalid job request"))
	case http.StatusForbidden:
		// Vblog 已在入口完成同一动作的鉴权；下游仍拒绝通常表示身份或 RBAC
		// 合同漂移，不能误导用户去申请业务权限。
		return apperror.New(http.StatusBadGateway, 50200, "pipeline authorization contract failed")
	case http.StatusNotFound:
		return apperror.NotFound("job or target node not found")
	case http.StatusConflict:
		return apperror.Conflict(safeRemoteMessage(remote, "job state conflict"))
	case http.StatusUnauthorized:
		return apperror.New(http.StatusBadGateway, 50200, "pipeline authorization contract failed")
	default:
		return apperror.New(http.StatusBadGateway, 50200, "pipeline service unavailable")
	}
}

func safeRemoteMessage(remote *RemoteError, fallback string) string {
	message := strings.TrimSpace(remote.Message)
	if message == "" || len(message) > 256 {
		return fallback
	}
	return message
}
