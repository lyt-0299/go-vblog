package router

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"vblog-stage1-book-api/internal/book"
	"vblog-stage1-book-api/internal/config"
	"vblog-stage1-book-api/internal/middleware"
	"vblog-stage1-book-api/internal/pkg/response"
)

type Dependencies struct {
	Config      config.Config
	Logger      *slog.Logger
	DB          *gorm.DB
	BookService *book.Service
}

func New(deps Dependencies) *gin.Engine {
	if deps.Config.App.Env == "prod" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.RequestID())
	r.Use(middleware.AccessLog(deps.Logger))
	r.Use(middleware.ErrorHandler(deps.Logger))

	r.GET("/healthz", func(c *gin.Context) {
		response.Success(c, gin.H{
			"status": "ok",
			"app":    deps.Config.App.Name,
			"env":    deps.Config.App.Env,
		})
	})

	v1 := r.Group("/api/v1")
	book.RegisterRoutes(v1, deps.BookService)

	return r
}
