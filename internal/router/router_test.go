package router

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"vblog-stage1-book-api/internal/book"
	"vblog-stage1-book-api/internal/config"
	"vblog-stage1-book-api/internal/observability"
	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/user"
)

type routeRegistrarFunc func(gin.IRouter)

func (f routeRegistrarFunc) RegisterRoutes(r gin.IRouter) { f(r) }

func TestAuditObservesStatusWrittenByErrorHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	observedStatus := 0
	auditMiddleware := func(c *gin.Context) {
		c.Next()
		// Audit 在 ErrorHandler 之后回栈，应该看到错误中间件写出的最终 400。
		observedStatus = c.Writer.Status()
	}
	r := New(Dependencies{
		Config: config.Config{App: config.AppConfig{Name: "test", Env: "test"}},
		Logger: log,
		Audit:  auditMiddleware,
		Handlers: []RouteRegistrar{routeRegistrarFunc(func(group gin.IRouter) {
			group.GET("/fail", func(c *gin.Context) {
				_ = c.Error(apperror.BadRequest("invalid request"))
			})
		})},
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/fail", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected response status 400, got %d", w.Code)
	}
	if observedStatus != http.StatusBadRequest {
		t.Fatalf("expected audit to observe final status 400, got %d", observedStatus)
	}
}

func TestAuditStillRunsAfterRecoveredPanic(t *testing.T) {
	gin.SetMode(gin.TestMode)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	observedStatus := 0
	auditMiddleware := func(c *gin.Context) {
		c.Next()
		observedStatus = c.Writer.Status()
	}
	r := New(Dependencies{
		Config: config.Config{App: config.AppConfig{Name: "test", Env: "test"}},
		Logger: log,
		Audit:  auditMiddleware,
		Handlers: []RouteRegistrar{routeRegistrarFunc(func(group gin.IRouter) {
			group.POST("/panic", func(*gin.Context) { panic("boom") })
		})},
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/panic", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d", w.Code)
	}
	if observedStatus != http.StatusInternalServerError {
		t.Fatalf("audit observed status=%d", observedStatus)
	}
}

func TestMetricsObserveFinalErrorAndPanicStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	metrics, err := observability.New("vblog", "test", func() uint64 { return 0 })
	if err != nil {
		t.Fatal(err)
	}
	router := New(Dependencies{
		Config:          config.Config{App: config.AppConfig{Name: "test", Env: "test"}},
		Logger:          log,
		Metrics:         metrics.Middleware(),
		MetricsEndpoint: gin.WrapH(metrics.Handler()),
		Handlers: []RouteRegistrar{routeRegistrarFunc(func(group gin.IRouter) {
			group.GET("/bad-request", func(c *gin.Context) {
				_ = c.Error(apperror.BadRequest("invalid request"))
			})
			group.GET("/panic", func(*gin.Context) { panic("boom") })
		})},
	})

	for path, wantStatus := range map[string]int{
		"/api/v1/bad-request": http.StatusBadRequest,
		"/api/v1/panic":       http.StatusInternalServerError,
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != wantStatus {
			t.Fatalf("%s status=%d", path, response.Code)
		}
	}

	if got := testutil.ToFloat64(
		metrics.HTTPRequests.WithLabelValues("GET", "/api/v1/bad-request", "400"),
	); got != 1 {
		t.Fatalf("400 metric=%v", got)
	}
	if got := testutil.ToFloat64(
		metrics.HTTPRequests.WithLabelValues("GET", "/api/v1/panic", "500"),
	); got != 1 {
		t.Fatalf("500 metric=%v", got)
	}
}

func TestBookRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	bookService := book.NewService(newRouterFakeRepository(), log)
	r := New(Dependencies{
		Config: config.Config{
			App: config.AppConfig{Name: "test", Env: "test"},
		},
		Logger: log,
		Handlers: []RouteRegistrar{
			book.NewHandler(bookService),
		},
	})

	body := strings.NewReader(`{
		"title": "Go API",
		"author": "nanchu",
		"isbn": "router-isbn-001",
		"price_cent": 100,
		"stock": 5
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/books", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d: %s", w.Code, w.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/books?keyword=api", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "Go API") {
		t.Fatalf("expected created book in list response, got %s", w.Body.String())
	}
}

func TestUserRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	bookService := book.NewService(newRouterFakeRepository(), log)
	userService := user.NewService(newRouterUserFakeRepository(), log)
	r := New(Dependencies{
		Config: config.Config{
			App: config.AppConfig{Name: "test", Env: "test"},
		},
		Logger: log,
		Handlers: []RouteRegistrar{
			book.NewHandler(bookService),
			user.NewHandler(userService),
		},
	})

	body := strings.NewReader(`{
		"username": "admin",
		"password": "admin123",
		"display_name": "管理员",
		"email": "admin@example.com"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/users", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d: %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "password_hash") {
		t.Fatalf("user response must not expose password_hash: %s", w.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/users?keyword=admin", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "admin") {
		t.Fatalf("expected created user in list response, got %s", w.Body.String())
	}
}

type routerFakeRepository struct {
	nextID uint
	items  map[uint]book.Book
}

func newRouterFakeRepository() *routerFakeRepository {
	return &routerFakeRepository{
		nextID: 1,
		items:  make(map[uint]book.Book),
	}
}

func (r *routerFakeRepository) Create(ctx context.Context, item book.Book) (book.Book, error) {
	for _, existing := range r.items {
		if existing.ISBN == item.ISBN {
			return book.Book{}, book.ErrBookConflict
		}
	}

	now := time.Now()
	item.ID = r.nextID
	item.CreatedAt = now
	item.UpdatedAt = now
	r.items[item.ID] = item
	r.nextID++
	return item, nil
}

func (r *routerFakeRepository) GetByID(ctx context.Context, id uint) (book.Book, error) {
	item, ok := r.items[id]
	if !ok {
		return book.Book{}, book.ErrBookNotFound
	}
	return item, nil
}

func (r *routerFakeRepository) List(ctx context.Context, query book.ListBooksQuery) ([]book.Book, int64, error) {
	keyword := strings.ToLower(query.Keyword)
	items := make([]book.Book, 0, len(r.items))
	for _, item := range r.items {
		if keyword == "" ||
			strings.Contains(strings.ToLower(item.Title), keyword) ||
			strings.Contains(strings.ToLower(item.Author), keyword) ||
			strings.Contains(strings.ToLower(item.ISBN), keyword) {
			items = append(items, item)
		}
	}

	total := int64(len(items))
	start := (query.Page - 1) * query.PageSize
	if start >= len(items) {
		return []book.Book{}, total, nil
	}
	end := start + query.PageSize
	if end > len(items) {
		end = len(items)
	}
	return items[start:end], total, nil
}

func (r *routerFakeRepository) Update(ctx context.Context, item book.Book) (book.Book, error) {
	if _, ok := r.items[item.ID]; !ok {
		return book.Book{}, book.ErrBookNotFound
	}
	item.UpdatedAt = time.Now()
	r.items[item.ID] = item
	return item, nil
}

func (r *routerFakeRepository) Delete(ctx context.Context, id uint) error {
	if _, ok := r.items[id]; !ok {
		return book.ErrBookNotFound
	}
	delete(r.items, id)
	return nil
}

type routerUserFakeRepository struct {
	nextID uint
	items  map[uint]user.User
}

func newRouterUserFakeRepository() *routerUserFakeRepository {
	return &routerUserFakeRepository{
		nextID: 1,
		items:  make(map[uint]user.User),
	}
}

func (r *routerUserFakeRepository) Create(ctx context.Context, item user.User) (user.User, error) {
	for _, existing := range r.items {
		if existing.Username == item.Username {
			return user.User{}, user.ErrUserConflict
		}
	}

	now := time.Now()
	item.ID = r.nextID
	item.CreatedAt = now
	item.UpdatedAt = now
	r.items[item.ID] = item
	r.nextID++
	return item, nil
}

func (r *routerUserFakeRepository) GetByID(ctx context.Context, id uint) (user.User, error) {
	item, ok := r.items[id]
	if !ok {
		return user.User{}, user.ErrUserNotFound
	}
	return item, nil
}

func (r *routerUserFakeRepository) GetByUsername(ctx context.Context, username string) (user.User, error) {
	for _, item := range r.items {
		if item.Username == username {
			return item, nil
		}
	}
	return user.User{}, user.ErrUserNotFound
}

func (r *routerUserFakeRepository) List(ctx context.Context, query user.ListUsersQuery) ([]user.User, int64, error) {
	keyword := strings.ToLower(query.Keyword)
	items := make([]user.User, 0, len(r.items))
	for _, item := range r.items {
		matchedKeyword := keyword == "" ||
			strings.Contains(strings.ToLower(item.Username), keyword) ||
			strings.Contains(strings.ToLower(item.DisplayName), keyword) ||
			strings.Contains(strings.ToLower(item.Email), keyword)
		matchedStatus := query.Status == "" || item.Status == query.Status
		if matchedKeyword && matchedStatus {
			items = append(items, item)
		}
	}

	total := int64(len(items))
	start := (query.Page - 1) * query.PageSize
	if start >= len(items) {
		return []user.User{}, total, nil
	}
	end := start + query.PageSize
	if end > len(items) {
		end = len(items)
	}
	return items[start:end], total, nil
}

func (r *routerUserFakeRepository) Update(ctx context.Context, item user.User) (user.User, error) {
	if _, ok := r.items[item.ID]; !ok {
		return user.User{}, user.ErrUserNotFound
	}
	item.UpdatedAt = time.Now()
	r.items[item.ID] = item
	return item, nil
}

func (r *routerUserFakeRepository) ChangeStatus(ctx context.Context, id uint, status string) (user.User, error) {
	item, ok := r.items[id]
	if !ok {
		return user.User{}, user.ErrUserNotFound
	}
	item.Status = status
	item.UpdatedAt = time.Now()
	r.items[id] = item
	return item, nil
}

func (r *routerUserFakeRepository) ExistsUsername(ctx context.Context, username string) (bool, error) {
	for _, item := range r.items {
		if item.Username == username {
			return true, nil
		}
	}
	return false, nil
}
