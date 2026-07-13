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
	Config          config.Config
	Logger          *slog.Logger
	Handlers        []RouteRegistrar
	Audit           gin.HandlerFunc
	Metrics         gin.HandlerFunc
	MetricsEndpoint gin.HandlerFunc
	Tracing         gin.HandlerFunc
	Ready           func(*gin.Context) error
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
	if deps.Tracing != nil {
		r.Use(deps.Tracing)
	}

	// AccessLog 记录 method/path/status/latency 等访问日志。
	r.Use(middleware.AccessLog(deps.Logger))

	// ErrorHandler 统一处理 Handler 里 c.Error(...) 记录的错误。
	r.Use(middleware.ErrorHandler(deps.Logger))
	if deps.Metrics != nil {
		r.Use(deps.Metrics)
	}
	if deps.Audit != nil {
		// 审计中间件在 c.Next 返回后读取最终 HTTP 状态和错误。
		r.Use(deps.Audit)
	}

	// 健康检查接口：只确认服务进程可用，不访问数据库。
	r.GET("/healthz", func(c *gin.Context) {
		response.Success(c, gin.H{
			"status": "ok",
			"app":    deps.Config.App.Name,
			"env":    deps.Config.App.Env,
		})
	})
	r.GET("/readyz", func(c *gin.Context) {
		if deps.Ready != nil {
			if err := deps.Ready(c); err != nil {
				deps.Logger.Error("readiness check failed", "request_id", c.GetString("request_id"), "error", err)
				c.JSON(503, gin.H{"status": "not_ready", "error": "dependency check failed"})
				return
			}
		}
		response.Success(c, gin.H{"status": "ready"})
	})
	if deps.MetricsEndpoint != nil {
		r.GET("/metrics", deps.MetricsEndpoint)
	}

	// 所有业务 API 统一挂在 /api/v1 下面，便于以后做版本升级。
	v1 := r.Group("/api/v1")

	for _, handler := range deps.Handlers {
		// Router 只依赖统一接口，不需要知道 Handler 属于哪个业务包。
		handler.RegisterRoutes(v1)
	}

	return r
}
