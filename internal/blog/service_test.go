package blog

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"vblog-stage1-book-api/internal/pkg/apperror"
)

func TestServiceCreateDefaultsDraftAndBindsAuthor(t *testing.T) {
	svc, repo := newTestBlogService()

	result, err := svc.Create(context.Background(), 7, CreateBlogRequest{
		Title:   " 第一篇博客 ",
		Content: "内容",
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if result.Status != StatusDraft {
		t.Fatalf("expected draft status, got %s", result.Status)
	}
	if result.AuthorID != 7 {
		t.Fatalf("expected author 7, got %d", result.AuthorID)
	}
	if repo.items[result.ID].Title != "第一篇博客" {
		t.Fatalf("expected trimmed title, got %q", repo.items[result.ID].Title)
	}
}

func TestServiceListFiltersAndNormalizesPagination(t *testing.T) {
	svc, _ := newTestBlogService()
	_, _ = svc.Create(context.Background(), 1, CreateBlogRequest{Title: "Go 发布系统", Content: "content", Status: StatusPublished})
	_, _ = svc.Create(context.Background(), 2, CreateBlogRequest{Title: "草稿", Content: "content", Status: StatusDraft})

	result, err := svc.List(context.Background(), 1, QueryBlogRequest{
		Keyword:  "go",
		Status:   StatusPublished,
		Page:     -1,
		PageSize: 1000,
	})
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if result.Page != DefaultPage {
		t.Fatalf("expected default page, got %d", result.Page)
	}
	if result.PageSize != MaxPageSize {
		t.Fatalf("expected max page size, got %d", result.PageSize)
	}
	if result.Total != 1 {
		t.Fatalf("expected one filtered blog, got %d", result.Total)
	}
}

func TestServiceListHidesOtherUsersDraftsAndArchivedBlogs(t *testing.T) {
	svc, _ := newTestBlogService()
	_, _ = svc.Create(context.Background(), 1, CreateBlogRequest{Title: "自己的草稿", Content: "content"})
	_, _ = svc.Create(context.Background(), 2, CreateBlogRequest{Title: "别人的草稿", Content: "content"})
	_, _ = svc.Create(context.Background(), 2, CreateBlogRequest{Title: "别人的已发布文章", Content: "content", Status: StatusPublished})
	_, _ = svc.Create(context.Background(), 2, CreateBlogRequest{Title: "别人的归档文章", Content: "content", Status: StatusArchived})

	result, err := svc.List(context.Background(), 1, QueryBlogRequest{})
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if result.Total != 2 {
		t.Fatalf("expected own draft and published blog, got %d items", result.Total)
	}
}

func TestServiceGetRejectsOtherUsersDraft(t *testing.T) {
	svc, _ := newTestBlogService()
	created, err := svc.Create(context.Background(), 1, CreateBlogRequest{Title: "草稿", Content: "content"})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	_, err = svc.Get(context.Background(), 2, created.ID)
	if err == nil {
		t.Fatal("expected forbidden error")
	}
	if appErr, ok := apperror.From(err); !ok || appErr.HTTPStatus != 403 {
		t.Fatalf("expected 403 app error, got %v", err)
	}
}

func TestServicePatchUpdatesZeroLikeValues(t *testing.T) {
	svc, _ := newTestBlogService()
	created, err := svc.Create(context.Background(), 1, CreateBlogRequest{
		Title:   "标题",
		Content: "content",
		Summary: "summary",
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	emptySummary := ""
	status := StatusPublished
	result, err := svc.Patch(context.Background(), 1, created.ID, PatchBlogRequest{
		Summary: &emptySummary,
		Status:  &status,
	})
	if err != nil {
		t.Fatalf("patch failed: %v", err)
	}
	if result.Summary != "" {
		t.Fatalf("expected empty summary, got %q", result.Summary)
	}
	if result.Status != StatusPublished {
		t.Fatalf("expected published status, got %s", result.Status)
	}
}

func TestServicePatchRejectsEmptyTitle(t *testing.T) {
	svc, _ := newTestBlogService()
	created, err := svc.Create(context.Background(), 1, CreateBlogRequest{Title: "标题", Content: "content"})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	emptyTitle := " "
	_, err = svc.Patch(context.Background(), 1, created.ID, PatchBlogRequest{Title: &emptyTitle})
	if err == nil {
		t.Fatal("expected empty title error")
	}
	if appErr, ok := apperror.From(err); !ok || appErr.HTTPStatus != 400 {
		t.Fatalf("expected 400 app error, got %v", err)
	}
}

func TestServiceDeleteRejectsOtherAuthor(t *testing.T) {
	svc, _ := newTestBlogService()
	created, err := svc.Create(context.Background(), 1, CreateBlogRequest{Title: "标题", Content: "content"})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	err = svc.Delete(context.Background(), 2, created.ID)
	if err == nil {
		t.Fatal("expected forbidden error")
	}
	if appErr, ok := apperror.From(err); !ok || appErr.HTTPStatus != 403 {
		t.Fatalf("expected 403 app error, got %v", err)
	}
}

func newTestBlogService() (*Service, *fakeBlogRepository) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := newFakeBlogRepository()
	return NewService(repo, log), repo
}

type fakeBlogRepository struct {
	nextID uint
	items  map[uint]Blog
}

func newFakeBlogRepository() *fakeBlogRepository {
	return &fakeBlogRepository{
		nextID: 1,
		items:  make(map[uint]Blog),
	}
}

func (r *fakeBlogRepository) Create(ctx context.Context, item Blog) (Blog, error) {
	item.ID = r.nextID
	r.nextID++
	item.CreatedAt = time.Now()
	item.UpdatedAt = time.Now()
	r.items[item.ID] = item
	return item, nil
}

func (r *fakeBlogRepository) GetByID(ctx context.Context, id uint) (Blog, error) {
	item, ok := r.items[id]
	if !ok {
		return Blog{}, ErrBlogNotFound
	}
	return item, nil
}

func (r *fakeBlogRepository) List(ctx context.Context, filter BlogListFilter) ([]Blog, int64, error) {
	keyword := strings.ToLower(strings.TrimSpace(filter.Keyword))
	items := make([]Blog, 0, len(r.items))
	for _, item := range r.items {
		if item.Status != StatusPublished && item.AuthorID != filter.ViewerUserID {
			continue
		}
		if filter.Status != "" && item.Status != filter.Status {
			continue
		}
		if filter.AuthorID > 0 && item.AuthorID != filter.AuthorID {
			continue
		}
		if filter.CategoryID > 0 && (item.CategoryID == nil || *item.CategoryID != filter.CategoryID) {
			continue
		}
		if keyword != "" &&
			!strings.Contains(strings.ToLower(item.Title), keyword) &&
			!strings.Contains(strings.ToLower(item.Summary), keyword) {
			continue
		}
		items = append(items, item)
	}
	return items, int64(len(items)), nil
}

func (r *fakeBlogRepository) UpdateFields(ctx context.Context, id uint, fields map[string]any) (Blog, error) {
	item, ok := r.items[id]
	if !ok {
		return Blog{}, ErrBlogNotFound
	}
	if value, ok := fields["title"].(string); ok {
		item.Title = value
	}
	if value, ok := fields["content"].(string); ok {
		item.Content = value
	}
	if value, ok := fields["summary"].(string); ok {
		item.Summary = value
	}
	if value, ok := fields["status"].(string); ok {
		item.Status = value
	}
	if value, ok := fields["category_id"].(*uint); ok {
		item.CategoryID = value
	}
	item.UpdatedAt = time.Now()
	r.items[id] = item
	return item, nil
}

func (r *fakeBlogRepository) Delete(ctx context.Context, id uint) error {
	if _, ok := r.items[id]; !ok {
		return ErrBlogNotFound
	}
	delete(r.items, id)
	return nil
}
