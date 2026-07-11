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

	"vblog-stage1-book-api/internal/audit"
	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/blog"
	"vblog-stage1-book-api/internal/book"
	"vblog-stage1-book-api/internal/cmdb"
	"vblog-stage1-book-api/internal/config"
	"vblog-stage1-book-api/internal/ioc"
	"vblog-stage1-book-api/internal/job"
	"vblog-stage1-book-api/internal/kube"
	"vblog-stage1-book-api/internal/middleware"
	"vblog-stage1-book-api/internal/observability"
	"vblog-stage1-book-api/internal/pkg/logger"
	"vblog-stage1-book-api/internal/rbac"
	"vblog-stage1-book-api/internal/release"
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

// New 创建应用需要的基础设施和业务对象，并完成 IoC 初始化。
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
	// databaseResource 把数据库连接池接入 IoC 的 Destroy 生命周期。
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
	// Auth 通过 IoC 取得 User Service，只依赖 UserProvider 需要的两种查询能力。
	authService := auth.NewService(userServiceFromContainer, tokenRepo, a.log)
	if err := a.container.Register(ioc.NamespaceDefault, "auth.service", authService); err != nil {
		return err
	}

	blogRepo := blog.NewGormRepository(a.db)
	blogService := blog.NewService(blogRepo, a.log)
	if err := a.container.Register(ioc.NamespaceDefault, "blog.service", blogService); err != nil {
		return err
	}

	rbacRepo := rbac.NewGormRepository(a.db)
	rbacService := rbac.NewService(rbacRepo, a.log)
	if err := a.container.Register(ioc.NamespaceDefault, "rbac.service", rbacService); err != nil {
		return err
	}
	cmdbRepo := cmdb.NewGormRepository(a.db)
	cmdbService := cmdb.NewService(cmdbRepo, a.log)
	if err := a.container.Register(ioc.NamespaceDefault, "cmdb.service", cmdbService); err != nil {
		return err
	}
	auditRepo := audit.NewGormRepository(a.db)
	auditRecorder := audit.NewRecorder(auditRepo, a.log, 512)
	if err := a.container.Register(ioc.NamespaceDefault, "audit.recorder", auditRecorder); err != nil {
		return err
	}
	jobRepo := job.NewGormRepository(a.db)
	jobService := job.NewService(jobRepo)
	jobRegistry := job.NewRegistry()
	if err := jobRegistry.Register("http_probe", job.NewHTTPProbeExecutor()); err != nil {
		return err
	}
	jobWorkers := job.NewWorkerPool(jobRepo, jobRegistry, a.log, a.cfg.App.Name, 2)
	if err := a.container.Register(ioc.NamespaceDefault, "job.repository", jobRepo); err != nil {
		return err
	}
	if err := a.container.Register(ioc.NamespaceDefault, "job.service", jobService); err != nil {
		return err
	}
	if err := a.container.Register(ioc.NamespaceDefault, "job.workers", jobWorkers); err != nil {
		return err
	}
	clusterRepo := kube.NewGormClusterRepository(a.db)
	kubeFactory := kube.NewClientFactory(clusterRepo, kube.EnvCredentialProvider{})
	kubeService := kube.NewService(kubeFactory)
	if err := a.container.Register(ioc.NamespaceDefault, "kube.service", kubeService); err != nil {
		return err
	}
	releaseRepo := release.NewGormRepository(a.db)
	releaseService := release.NewService(releaseRepo, jobService)
	if err := jobRegistry.Register("release_pipeline", release.NewExecutor(kubeService, releaseRepo)); err != nil {
		return err
	}
	if err := a.container.Register(ioc.NamespaceDefault, "release.service", releaseService); err != nil {
		return err
	}
	metrics := observability.New(a.cfg.App.Name, a.cfg.App.Env)
	metricsRefresher := observability.NewRefresher(a.db, metrics, auditRecorder.Dropped, a.log)
	if err := a.container.Register(ioc.NamespaceDefault, "metrics.refresher", metricsRefresher); err != nil {
		return err
	}

	bookHandler := book.NewHandler(bookService)
	userHandler := user.NewHandler(userService)
	authRequired := middleware.Auth(authService)
	authHandler := auth.NewHandler(authService, authRequired)
	blogHandler := blog.NewHandler(blogService, authRequired)
	rbacHandler := rbac.NewHandler(rbacService, authRequired)
	cmdbHandler := cmdb.NewHandler(cmdbService, authRequired, rbacService)
	auditHandler := audit.NewHandler(auditRepo, authRequired, rbacService)
	jobHandler := job.NewHandler(jobService, authRequired, rbacService)
	kubeHandler := kube.NewHandler(kubeService, authRequired, rbacService)
	releaseHandler := release.NewHandler(releaseService, authRequired, rbacService)
	for _, item := range []struct {
		name    string
		handler any
	}{
		{name: "book", handler: bookHandler},
		{name: "user", handler: userHandler},
		{name: "auth", handler: authHandler},
		{name: "blog", handler: blogHandler},
		{name: "rbac", handler: rbacHandler},
		{name: "cmdb", handler: cmdbHandler},
		{name: "audit", handler: auditHandler},
		{name: "job", handler: jobHandler},
		{name: "kube", handler: kubeHandler},
		{name: "release", handler: releaseHandler},
	} {
		if err := a.container.Register(ioc.NamespaceController, item.name, item.handler); err != nil {
			return err
		}
	}

	handlers, err := a.routeRegistrars("book", "user", "auth", "blog", "rbac", "cmdb", "audit", "job", "kube", "release")
	if err != nil {
		return err
	}

	a.engine = router.New(router.Dependencies{
		Config:          a.cfg,
		Logger:          a.log,
		Handlers:        handlers,
		Audit:           audit.Middleware(auditRecorder),
		Metrics:         metrics.Middleware(),
		MetricsEndpoint: metrics.Handler(),
		Tracing:         observability.TraceContextMiddleware(),
		Ready: func(c *gin.Context) error {
			sqlDB, err := a.db.DB()
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
			defer cancel()
			return sqlDB.PingContext(ctx)
		},
	})
	return a.container.Register(ioc.NamespaceAPI, "http.engine", a.engine)
}

func (a *App) routeRegistrars(names ...string) ([]router.RouteRegistrar, error) {
	handlers := make([]router.RouteRegistrar, 0, len(names))
	for _, name := range names {
		value, ok := a.container.Get(ioc.NamespaceController, name)
		if !ok {
			return nil, fmt.Errorf("controller %s not found", name)
		}
		handler, ok := value.(router.RouteRegistrar)
		if !ok {
			return nil, fmt.Errorf("controller %s does not implement router.RouteRegistrar", name)
		}
		handlers = append(handlers, handler)
	}
	return handlers, nil
}

// Migrate 根据当前阶段的模型执行数据库自动迁移。
func (a *App) Migrate(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.db.WithContext(ctx).AutoMigrate(
		&book.Book{},
		&user.User{},
		&auth.Token{},
		&blog.Blog{},
		&rbac.Role{},
		&rbac.Permission{},
		&rbac.UserRole{},
		&rbac.RolePermission{},
		&cmdb.Host{},
		&cmdb.AssetChange{},
		&cmdb.SyncRun{},
		&cmdb.Credential{},
		&audit.Event{},
		&audit.Outbox{},
		&job.Definition{},
		&job.Run{},
		&job.Log{},
		&kube.Cluster{},
		&release.Release{},
		&release.Approval{},
		&release.DeploymentRecord{},
	); err != nil {
		return fmt.Errorf("auto migrate: %w", err)
	}
	rbacService, err := ioc.GetAs[*rbac.Service](a.container, ioc.NamespaceDefault, "rbac.service")
	if err != nil {
		return err
	}
	if err := rbacService.Seed(ctx); err != nil {
		return fmt.Errorf("seed rbac: %w", err)
	}
	jobRepo, err := ioc.GetAs[*job.GormRepository](a.container, ioc.NamespaceDefault, "job.repository")
	if err != nil {
		return err
	}
	if err := jobRepo.Seed(ctx); err != nil {
		return fmt.Errorf("seed jobs: %w", err)
	}
	a.log.Info("database migration completed")
	return nil
}

// Run 启动 HTTP 服务，并在 Context 取消时按顺序关闭 HTTP 和底层资源。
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

// Close 通过 sync.Once 保证资源释放最多执行一次。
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
