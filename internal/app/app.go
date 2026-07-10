package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"gorm.io/gorm"

	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/blog"
	"vblog-stage1-book-api/internal/book"
	"vblog-stage1-book-api/internal/config"
	"vblog-stage1-book-api/internal/ioc"
	"vblog-stage1-book-api/internal/middleware"
	"vblog-stage1-book-api/internal/pkg/logger"
	"vblog-stage1-book-api/internal/router"
	"vblog-stage1-book-api/internal/store"
	"vblog-stage1-book-api/internal/user"

	"github.com/gin-gonic/gin"
)

const shutdownTimeout = 10 * time.Second

type App struct {
	cfg       config.Config
	log       *slog.Logger
	db        *gorm.DB
	container *ioc.Container
	engine    *gin.Engine
	closeOnce sync.Once
	closeErr  error
}

func New(ctx context.Context, cfg config.Config) (*App, error) {
	log := logger.New(cfg.Log)
	db, err := store.OpenMySQL(ctx, cfg.Database, log)
	if err != nil {
		return nil, err
	}

	container := ioc.New()
	app := &App{
		cfg:       cfg,
		log:       log,
		db:        db,
		container: container,
	}

	if err := app.registerDependencies(); err != nil {
		_ = app.Close(context.Background())
		return nil, err
	}
	if err := container.Init(ctx); err != nil {
		_ = app.Close(context.Background())
		return nil, err
	}
	return app, nil
}

func (a *App) registerDependencies() error {
	if err := a.container.Register(ioc.NamespaceDefault, "database", &databaseResource{db: a.db}); err != nil {
		return err
	}

	bookRepo := book.NewGormRepository(a.db)
	bookService := book.NewService(bookRepo, a.log)
	if err := a.container.Register(ioc.NamespaceDefault, "book.service", bookService); err != nil {
		return err
	}

	userRepo := user.NewGormRepository(a.db)
	userService := user.NewService(userRepo, a.log)
	if err := a.container.Register(ioc.NamespaceDefault, "user.service", userService); err != nil {
		return err
	}
	userServiceFromContainer, err := ioc.GetAs[*user.Service](a.container, ioc.NamespaceDefault, "user.service")
	if err != nil {
		return err
	}

	tokenRepo := auth.NewGormRepository(a.db)
	authService := auth.NewServiceWithUserService(userServiceFromContainer, tokenRepo, a.log)
	if err := a.container.Register(ioc.NamespaceDefault, "auth.service", authService); err != nil {
		return err
	}

	blogRepo := blog.NewGormRepository(a.db)
	blogService := blog.NewService(blogRepo, a.log)
	if err := a.container.Register(ioc.NamespaceDefault, "blog.service", blogService); err != nil {
		return err
	}

	bookHandler := book.NewHandler(bookService)
	userHandler := user.NewHandler(userService)
	authRequired := middleware.Auth(authService)
	authHandler := auth.NewHandler(authService, authRequired)
	blogHandler := blog.NewHandler(blogService, authRequired)
	for _, item := range []struct {
		name    string
		handler any
	}{
		{name: "book", handler: bookHandler},
		{name: "user", handler: userHandler},
		{name: "auth", handler: authHandler},
		{name: "blog", handler: blogHandler},
	} {
		if err := a.container.Register(ioc.NamespaceController, item.name, item.handler); err != nil {
			return err
		}
	}

	bookHandler, err = ioc.GetAs[*book.Handler](a.container, ioc.NamespaceController, "book")
	if err != nil {
		return err
	}
	userHandler, err = ioc.GetAs[*user.Handler](a.container, ioc.NamespaceController, "user")
	if err != nil {
		return err
	}
	authHandler, err = ioc.GetAs[*auth.Handler](a.container, ioc.NamespaceController, "auth")
	if err != nil {
		return err
	}
	blogHandler, err = ioc.GetAs[*blog.Handler](a.container, ioc.NamespaceController, "blog")
	if err != nil {
		return err
	}

	a.engine = router.New(router.Dependencies{
		Config: a.cfg,
		Logger: a.log,
		Handlers: []router.RouteRegistrar{
			bookHandler,
			userHandler,
			authHandler,
			blogHandler,
		},
	})
	return a.container.Register(ioc.NamespaceAPI, "http.engine", a.engine)
}

func (a *App) Migrate(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.db.WithContext(ctx).AutoMigrate(
		&book.Book{},
		&user.User{},
		&auth.Token{},
		&blog.Blog{},
	); err != nil {
		return fmt.Errorf("auto migrate: %w", err)
	}
	a.log.Info("database migration completed")
	return nil
}

func (a *App) Run(ctx context.Context) error {
	server := &http.Server{
		Addr:         a.cfg.HTTP.Addr,
		Handler:      a.engine,
		ReadTimeout:  a.cfg.HTTP.ReadTimeoutDuration(),
		WriteTimeout: a.cfg.HTTP.WriteTimeoutDuration(),
		IdleTimeout:  a.cfg.HTTP.IdleTimeoutDuration(),
	}

	serverErr := make(chan error, 1)
	go func() {
		a.log.Info("http server started", "addr", server.Addr)
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if errors.Is(err, http.ErrServerClosed) {
			return a.Close(context.Background())
		}
		_ = a.Close(context.Background())
		return fmt.Errorf("http server failed: %w", err)
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()

		a.log.Info("http server is shutting down", "reason", ctx.Err())
		shutdownErr := server.Shutdown(shutdownCtx)
		closeErr := a.Close(shutdownCtx)
		if shutdownErr == nil && closeErr == nil {
			a.log.Info("graceful shutdown completed")
		}
		return errors.Join(shutdownErr, closeErr)
	}
}

func (a *App) Close(ctx context.Context) error {
	a.closeOnce.Do(func() {
		a.closeErr = a.container.Destroy(ctx)
	})
	return a.closeErr
}

type databaseResource struct {
	db *gorm.DB
}

func (r *databaseResource) Destroy(context.Context) error {
	sqlDB, err := r.db.DB()
	if err != nil {
		return fmt.Errorf("get sql db for close: %w", err)
	}
	if err := sqlDB.Close(); err != nil {
		return fmt.Errorf("close database: %w", err)
	}
	return nil
}
