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
	"vblog-stage1-book-api/internal/book"
	"vblog-stage1-book-api/internal/config"
	"vblog-stage1-book-api/internal/pkg/logger"
	"vblog-stage1-book-api/internal/router"
	"vblog-stage1-book-api/internal/store"
)

func main() {
	configPath := flag.String("config", "configs/config.json", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		slog.Error("load config failed", "error", err)
		os.Exit(1)
	}

	log := logger.New(cfg.Log)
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

	if cfg.Database.AutoMigrate {
		if err := db.AutoMigrate(&book.Book{}); err != nil {
			log.Error("auto migrate failed", "error", err)
			os.Exit(1)
		}
	}

	bookRepo := book.NewGormRepository(db)
	bookService := book.NewService(bookRepo, log)
	engine := router.New(router.Dependencies{
		Config:      cfg,
		Logger:      log,
		BookService: bookService,
		DB:          db,
	})

	server := &http.Server{
		Addr:         cfg.HTTP.Addr,
		Handler:      engine,
		ReadTimeout:  cfg.HTTP.ReadTimeoutDuration(),
		WriteTimeout: cfg.HTTP.WriteTimeoutDuration(),
		IdleTimeout:  cfg.HTTP.IdleTimeoutDuration(),
	}

	go func() {
		log.Info("http server started", "addr", server.Addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("http server failed", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	log.Info("http server is shutting down")
	if err := server.Shutdown(ctx); err != nil {
		log.Error("shutdown server failed", "error", err)
		os.Exit(1)
	}
	log.Info("http server stopped")
}
