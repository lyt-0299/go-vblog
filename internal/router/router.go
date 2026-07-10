package router

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/blog"
	"vblog-stage1-book-api/internal/book"
	"vblog-stage1-book-api/internal/config"
	"vblog-stage1-book-api/internal/middleware"
	"vblog-stage1-book-api/internal/pkg/response"
	"vblog-stage1-book-api/internal/user"
)

type Dependencies struct {
	Config      config.Config
	Logger      *slog.Logger
	DB          *gorm.DB
	BookService *book.Service
	UserService *user.Service
	AuthService *auth.Service
	BlogService *blog.Service
}

func New(deps Dependencies) *gin.Engine {
	if deps.Config.App.Env == "prod" {
		gin.SetMode(gin.ReleaseMode)
	}

	// 创建 Gin Engine。它是整个 HTTP 服务的路由入口。
	r := gin.New()

	// Recovery 防止某个 Handler panic 后整个服务直接崩溃。
	r.Use(gin.Recovery())

	// RequestID 给每个请求生成追踪 ID，方便排查日志。
	r.Use(middleware.RequestID())

	// AccessLog 记录 method/path/status/latency 等访问日志。
	r.Use(middleware.AccessLog(deps.Logger))

	// ErrorHandler 统一处理 Handler 里 c.Error(...) 记录的错误。
	r.Use(middleware.ErrorHandler(deps.Logger))

	// 健康检查接口：只确认服务进程可用，不访问数据库。
	r.GET("/healthz", func(c *gin.Context) {
		response.Success(c, gin.H{
			"status": "ok",
			"app":    deps.Config.App.Name,
			"env":    deps.Config.App.Env,
		})
	})

	// 所有业务 API 统一挂在 /api/v1 下面，便于以后做版本升级。
	v1 := r.Group("/api/v1")

	// 注册 Book 模块路由，最终路径是 /api/v1/books。
	book.RegisterRoutes(v1, deps.BookService)

	// 注册 User 模块路由，最终路径是 /api/v1/users。
	user.RegisterRoutes(v1, deps.UserService)

	// 注册 Auth 模块路由，最终路径是 /api/v1/auth。
	auth.RegisterRoutes(v1, deps.AuthService, middleware.Auth(deps.AuthService))

	// 注册 Blog 模块路由，最终路径是 /api/v1/blogs。
	blog.RegisterRoutes(v1, deps.BlogService, middleware.Auth(deps.AuthService))

	return r
}
