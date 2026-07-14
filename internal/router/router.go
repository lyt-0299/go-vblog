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
	Ready           func(*gin.Context) error
}

// New 创建 Gin Engine、安装全局中间件并挂载业务路由。
func New(deps Dependencies) *gin.Engine {
	if deps.Config.App.Env == "prod" {
		gin.SetMode(gin.ReleaseMode)
	}

	// 创建 Gin Engine。它是整个 HTTP 服务的路由入口。
	r := gin.New()
	// 禁用 Gin 默认的“信任全部代理”。审计模块使用显式 CIDR 解析器处理转发链。
	_ = r.SetTrustedProxies(nil)

	// RequestID 给每个请求生成追踪 ID，方便排查日志。
	r.Use(middleware.RequestID())

	// AccessLog 记录 method/path/status/latency 等访问日志。
	r.Use(middleware.AccessLog(deps.Logger))

	if deps.Audit != nil {
		// Audit 同时包在 Recovery 和 ErrorHandler 外层。下游 panic 先由 Recovery 写成 500，
		// 普通错误先由 ErrorHandler 写成 4xx/5xx，Audit 返回时都能读取最终状态。
		r.Use(deps.Audit)
	}
	if deps.Metrics != nil {
		// Metrics 也必须位于 Recovery 和 ErrorHandler 外层，才能读取最终 4xx/5xx。
		r.Use(deps.Metrics)
	}
	// Recovery 必须位于 Audit/Metrics 内层，否则 panic 展开外层栈帧后才被恢复，会漏记。
	r.Use(gin.Recovery())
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
