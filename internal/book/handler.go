package book

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/response"
)

type Handler struct {
	// Handler 只处理 HTTP 参数和响应，不直接写业务逻辑。
	// 真正的业务规则交给 Service。
	bookService *Service
}

// NewHandler 注入 Book Service，创建 HTTP Handler。
func NewHandler(bookService *Service) *Handler {
	return &Handler{bookService: bookService}
}

// RegisterRoutes 把 Book API 挂载到传入的版本路由组。
func (h *Handler) RegisterRoutes(router gin.IRouter) {
	// 创建 Handler，并把业务 Service 注入进来。
	// 在 /api/v1 下面继续分组，得到 /api/v1/books。
	books := router.Group("/books")
	{
		// POST /api/v1/books：创建书籍。
		books.POST("", h.Create)

		// GET /api/v1/books：查询书籍列表。
		books.GET("", h.List)

		// GET /api/v1/books/:id：查询书籍详情，:id 是路径参数。
		books.GET("/:id", h.Get)

		// PATCH /api/v1/books/:id：局部更新书籍。
		books.PATCH("/:id", h.Update)

		// DELETE /api/v1/books/:id：删除书籍。
		books.DELETE("/:id", h.Delete)
	}
}

func (h *Handler) Create(c *gin.Context) {
	// req 用来接收客户端 JSON 请求体。
	var req CreateBookRequest

	// ShouldBindJSON 会解析 JSON，并根据 binding tag 做基础校验。
	if err := c.ShouldBindJSON(&req); err != nil {
		// 不直接返回 JSON，而是把错误交给统一错误处理中间件。
		_ = c.Error(apperror.BadRequest("invalid book payload: " + err.Error()))
		return
	}

	// Handler 不写业务规则，调用 Service 完成创建逻辑。
	item, err := h.bookService.Create(c.Request.Context(), req)
	if err != nil {
		_ = c.Error(err)
		return
	}

	// 创建成功返回 201 和统一 JSON 响应。
	response.Created(c, item)
}

func (h *Handler) List(c *gin.Context) {
	// 查询参数来自 URL，例如 ?page=1&page_size=10&keyword=go。
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))
	query := ListBooksQuery{
		Keyword:  c.Query("keyword"),
		Page:     page,
		PageSize: pageSize,
	}

	// 列表业务交给 Service，Service 会做分页默认值和最大 page_size 限制。
	items, err := h.bookService.List(c.Request.Context(), query)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, items)
}

func (h *Handler) Get(c *gin.Context) {
	// 路径参数 :id 是字符串，这里统一解析成 uint。
	id, err := parseID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}

	item, err := h.bookService.Get(c.Request.Context(), id)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, item)
}

func (h *Handler) Update(c *gin.Context) {
	// 先解析路径里的书籍 ID。
	id, err := parseID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}

	// UpdateBookRequest 使用指针字段，用来区分“没传”和“传了零值”。
	var req UpdateBookRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperror.BadRequest("invalid book payload: " + err.Error()))
		return
	}

	item, err := h.bookService.Update(c.Request.Context(), id, req)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, item)
}

func (h *Handler) Delete(c *gin.Context) {
	// 删除哪个资源由路径参数决定，例如 DELETE /api/v1/books/1。
	id, err := parseID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)
		return
	}

	if err := h.bookService.Delete(c.Request.Context(), id); err != nil {
		_ = c.Error(err)
		return
	}

	response.Success(c, gin.H{"deleted": true})
}

func parseID(value string) (uint, error) {
	// Gin 取到的路径参数永远是字符串，需要转成数字。
	id, err := strconv.ParseUint(value, 10, 64)
	if err != nil || id == 0 {
		return 0, apperror.BadRequest("invalid id")
	}
	return uint(id), nil
}
