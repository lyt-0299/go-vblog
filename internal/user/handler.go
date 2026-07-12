package user

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/response"
)

type Handler struct {
	// userService 由路由装配时注入；Handler 只通过 Service 进入业务层。
	userService *Service
}

func RegisterRoutes(group *gin.RouterGroup, userService *Service) {
	// group 是 router 创建的 /api/v1 路由组；这里继续挂载 /users 子路由。
	h := &Handler{userService: userService}

	users := group.Group("/users")
	{
		users.POST("", h.Create)
		users.GET("", h.List)
		users.GET("/:id", h.Get)
		users.PATCH("/:id", h.Update)
		users.PATCH("/:id/status", h.ChangeStatus)
	}
}

func (h *Handler) Create(c *gin.Context) {
	// c 由 Gin 为本次 HTTP 请求创建；req 接收 JSON Body。
	var req CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid user payload: " + err.Error()))
		return
	}

	// Request.Context() 把客户端取消传给 Service；item 是不含 password_hash 的 UserResponse。
	item, err := h.userService.Create(c.Request.Context(), req)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response.Created(c, item)
}

func (h *Handler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))
	query := ListUsersQuery{
		Keyword:  c.Query("keyword"),
		Status:   c.Query("status"),
		Page:     page,
		PageSize: pageSize,
	}

	items, err := h.userService.List(c.Request.Context(), query)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, items)
}

func (h *Handler) Get(c *gin.Context) {
	id, err := parseID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}

	item, err := h.userService.Get(c.Request.Context(), id)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, item)
}

func (h *Handler) Update(c *gin.Context) {
	id, err := parseID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}

	var req UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid user payload: " + err.Error()))
		return
	}

	item, err := h.userService.Update(c.Request.Context(), id, req)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, item)
}

func (h *Handler) ChangeStatus(c *gin.Context) {
	id, err := parseID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}

	var req ChangeUserStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid user status payload: " + err.Error()))
		return
	}

	item, err := h.userService.ChangeStatus(c.Request.Context(), id, req)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, item)
}

func parseID(value string) (uint, error) {
	id, err := strconv.ParseUint(value, 10, 64)
	if err != nil || id == 0 {
		return 0, apperror.BadRequest("invalid id")
	}
	return uint(id), nil
}
