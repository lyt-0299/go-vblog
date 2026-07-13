package router

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"vblog-stage1-book-api/internal/config"
	"vblog-stage1-book-api/internal/middleware"
	"vblog-stage1-book-api/internal/pkg/response"
)

// RouteRegistrar 是所有业务 Handler 统一实现的路由注册契约。
type RouteRegistrar interface {
	RegisterRoutes(gin.IRouter)
}

// Dependencies 是创建 Gin Engine 所需的 HTTP 层依赖。
type Dependencies struct {
	Config   config.Config
	Logger   *slog.Logger
	Handlers []RouteRegistrar
	Audit    gin.HandlerFunc
}

// New 创建 Gin Engine、安装全局中间件并挂载业务路由。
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

	if deps.Audit != nil {
		// Audit 必须包在 ErrorHandler 外层：Gin 按注册顺序进入、按相反顺序返回。
		// 这样 ErrorHandler 先把 c.Error 转成最终 4xx/5xx，Audit 返回时才能读到真实状态。
		r.Use(deps.Audit)
	}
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

	for _, handler := range deps.Handlers {
		// Router 只依赖统一接口，不需要知道 Handler 属于哪个业务包。
		handler.RegisterRoutes(v1)
	}

	return r
}
