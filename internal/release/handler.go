package release

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/requestid"
	"vblog-stage1-book-api/internal/pkg/response"
	"vblog-stage1-book-api/internal/rbac"
)

const maxReleaseBodyBytes int64 = 16 << 10

type Handler struct {
	service      *Service
	authRequired gin.HandlerFunc
	permissions  rbac.PermissionChecker
}

func NewHandler(
	service *Service,
	authRequired gin.HandlerFunc,
	permissions rbac.PermissionChecker,
) *Handler {
	return &Handler{service: service, authRequired: authRequired, permissions: permissions}
}

func (h *Handler) RegisterRoutes(router gin.IRouter) {
	routes := router.Group("/releases")
	routes.Use(h.authRequired)
	{
		routes.GET("", rbac.Require(h.permissions, rbac.PermissionReleaseRead), h.List)
		routes.GET("/:id", rbac.Require(h.permissions, rbac.PermissionReleaseRead), h.Get)
		routes.POST("", rbac.Require(h.permissions, rbac.PermissionReleaseApply), h.Create)
		routes.POST("/:id/decision", rbac.Require(h.permissions, rbac.PermissionReleaseApprove), h.Decide)
	}
}

func (h *Handler) Create(c *gin.Context) {
	identity, err := auth.CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxReleaseBodyBytes)
	var input CreateRequest
	if err := decodeAndValidateJSON(c.Request.Body, &input); err != nil {
		handleDecodeError(c, err)
		return
	}
	item, err := h.service.Create(c.Request.Context(), identity.User.ID, input)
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
	page, err := positiveInt(c.Query("page"), 1, 1_000_000)
	if err != nil {
		_ = c.Error(apperror.BadRequest("page must be a positive integer"))
		return
	}
	size, err := positiveInt(c.Query("page_size"), 20, 100)
	if err != nil {
		_ = c.Error(apperror.BadRequest("page_size must be between 1 and 100"))
		return
	}
	items, err := h.service.List(c.Request.Context(), identity.User.ID, c.Query("status"), page, size)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) Get(c *gin.Context) {
	identity, id, ok := identityAndID(c)
	if !ok {
		return
	}
	item, err := h.service.GetDetail(
		c.Request.Context(), identity.User.ID, currentRequestID(c), id,
	)
	if err != nil {
		_ = c.Error(err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) Decide(c *gin.Context) {
	identity, id, ok := identityAndID(c)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxReleaseBodyBytes)
	var input DecisionRequest
	if err := decodeAndValidateJSON(c.Request.Body, &input); err != nil {
		handleDecodeError(c, err)
		return
	}
	item, err := h.service.Decide(
		c.Request.Context(), identity.User.ID, currentRequestID(c), id, input,
	)
	if err != nil {
		_ = c.Error(err)
		return
	}
	if item.Release.Status == StatusSubmitted {
		response.JSON(c, http.StatusAccepted, 0, "accepted", item)
		return
	}
	response.Success(c, item)
}

func identityAndID(c *gin.Context) (auth.Identity, uint, bool) {
	identity, err := auth.CurrentIdentity(c)
	if err != nil {
		_ = c.Error(err)
		return auth.Identity{}, 0, false
	}
	id64, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id64 == 0 {
		_ = c.Error(apperror.BadRequest("invalid release id"))
		return auth.Identity{}, 0, false
	}
	return identity, uint(id64), true
}

func decodeJSON(body io.Reader, target any) error {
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

func decodeAndValidateJSON(body io.Reader, target any) error {
	if err := decodeJSON(body, target); err != nil {
		return err
	}
	return binding.Validator.ValidateStruct(target)
}

func handleDecodeError(c *gin.Context, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		_ = c.Error(apperror.New(http.StatusRequestEntityTooLarge, 41300, "release payload is too large"))
		return
	}
	_ = c.Error(apperror.BadRequest("invalid release payload"))
}

func positiveInt(raw string, fallback int, maximum int) (int, error) {
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 || maximum > 0 && value > maximum {
		return 0, errors.New("invalid positive integer")
	}
	return value, nil
}

func currentRequestID(c *gin.Context) string {
	value, _ := c.Get(requestid.ContextKey)
	requestID, _ := value.(string)
	return requestID
}
