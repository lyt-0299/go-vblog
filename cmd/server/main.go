package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/blog"
	"vblog-stage1-book-api/internal/book"
	"vblog-stage1-book-api/internal/config"
	"vblog-stage1-book-api/internal/pkg/logger"
	"vblog-stage1-book-api/internal/router"
	"vblog-stage1-book-api/internal/store"
	"vblog-stage1-book-api/internal/user"
)

func main() {
	// 定义命令行参数 -config。
	// 不传时默认读取 configs/config.json。
	configPath := flag.String("config", "configs/config.json", "path to config file")
	flag.Parse()

	// 加载配置文件，把 JSON 配置转换成 Go 结构体。
	cfg, err := config.Load(*configPath)
	if err != nil {
		slog.Error("load config failed", "error", err)
		os.Exit(1)
	}

	// 根据配置创建统一日志对象，后续各层都复用这个 logger。
	log := logger.New(cfg.Log)

	// 打开 MySQL 连接，返回 GORM 的数据库入口。
	db, err := store.OpenMySQL(context.Background(), cfg.Database, log)
	if err != nil {
		log.Error("open database failed", "error", err)
		os.Exit(1)
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.Error("get database pool failed", "error", err)
		os.Exit(1)
	}
	// sqlDB 是真正的连接池；HTTP 停止后再释放，避免请求仍在使用已关闭连接。
	defer func() {
		if err := sqlDB.Close(); err != nil {
			log.Error("close database failed", "error", err)
		}
	}()

	// 学习阶段开启 AutoMigrate，让 GORM 根据 Model 结构体自动创建/更新数据表。
	if cfg.Database.AutoMigrate {
		if err := db.AutoMigrate(&book.Book{}, &user.User{}, &auth.Token{}, &blog.Blog{}); err != nil {
			log.Error("auto migrate failed", "error", err)
			os.Exit(1)
		}
	}

	// 组装 Book 模块依赖：Repository 管数据库，Service 管业务规则。
	bookRepo := book.NewGormRepository(db)
	bookService := book.NewService(bookRepo, log)

	// 组装 User 模块依赖：Repository 管 users 表，Service 管用户业务规则。
	userRepo := user.NewGormRepository(db)
	userService := user.NewService(userRepo, log)

	// 组装 Auth 模块依赖：Auth 复用 User Repository 校验账号，再用 Token Repository 管登录态。
	tokenRepo := auth.NewGormRepository(db)
	authService := auth.NewService(userRepo, tokenRepo, log)

	// 组装 Blog 模块依赖：Blog 是第五阶段标准 CRUD 业务模块。
	blogRepo := blog.NewGormRepository(db)
	blogService := blog.NewService(blogRepo, log)

	// 创建 Gin 路由，把配置、日志、业务服务等依赖交给 router 包。
	engine := router.New(router.Dependencies{
		Config:      cfg,
		Logger:      log,
		BookService: bookService,
		UserService: userService,
		AuthService: authService,
		BlogService: blogService,
		DB:          db,
	})

	// http.Server 真正负责监听端口。
	// Gin Engine 作为 Handler，负责处理具体路由。
	server := &http.Server{
		Addr:         cfg.HTTP.Addr,
		Handler:      engine,
		ReadTimeout:  cfg.HTTP.ReadTimeoutDuration(),
		WriteTimeout: cfg.HTTP.WriteTimeoutDuration(),
		IdleTimeout:  cfg.HTTP.IdleTimeoutDuration(),
	}

	// 单独开 goroutine 启动 HTTP 服务。
	// 主 goroutine 留下来等待退出信号，实现优雅关闭。
	go func() {
		log.Info("http server started", "addr", server.Addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("http server failed", "error", err)
			os.Exit(1)
		}
	}()

	// 监听 Ctrl+C 或系统终止信号。
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	// 收到退出信号后，给服务最多 10 秒处理已有请求。
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	log.Info("http server is shutting down")
	if err := server.Shutdown(ctx); err != nil {
		log.Error("shutdown server failed", "error", err)
		os.Exit(1)
	}
	log.Info("http server stopped")
}
