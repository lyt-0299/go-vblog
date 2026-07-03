package book

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestServiceCreateListUpdateDelete(t *testing.T) {
	svc := newTestService()

	created, err := svc.Create(context.Background(), CreateBookRequest{
		Title:     "Go Project",
		Author:    "nanchu",
		ISBN:      "isbn-001",
		PriceCent: 9900,
		Stock:     10,
	})
	if err != nil {
		t.Fatalf("create book failed: %v", err)
	}
	if created.ID == 0 {
		t.Fatal("expected created book id")
	}

	list, err := svc.List(context.Background(), ListBooksQuery{Keyword: "go", Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("list books failed: %v", err)
	}
	if list.Total != 1 {
		t.Fatalf("expected total 1, got %d", list.Total)
	}

	stock := 20
	updated, err := svc.Update(context.Background(), created.ID, UpdateBookRequest{Stock: &stock})
	if err != nil {
		t.Fatalf("update book failed: %v", err)
	}
	if updated.Stock != 20 {
		t.Fatalf("expected stock 20, got %d", updated.Stock)
	}

	if err := svc.Delete(context.Background(), created.ID); err != nil {
		t.Fatalf("delete book failed: %v", err)
	}
}

func TestServiceUpdateStockToZero(t *testing.T) {
	svc := newTestService()

	created, err := svc.Create(context.Background(), CreateBookRequest{
		Title:     "Go Project",
		Author:    "nanchu",
		ISBN:      "isbn-zero-stock",
		PriceCent: 9900,
		Stock:     10,
	})
	if err != nil {
		t.Fatalf("create book failed: %v", err)
	}

	stock := 0
	updated, err := svc.Update(context.Background(), created.ID, UpdateBookRequest{Stock: &stock})
	if err != nil {
		t.Fatalf("update book failed: %v", err)
	}
	if updated.Stock != 0 {
		t.Fatalf("expected stock 0, got %d", updated.Stock)
	}
}

func TestServiceRejectDuplicateISBN(t *testing.T) {
	svc := newTestService()
	req := CreateBookRequest{
		Title:     "Book A",
		Author:    "nanchu",
		ISBN:      "same-isbn",
		PriceCent: 100,
		Stock:     1,
	}

	if _, err := svc.Create(context.Background(), req); err != nil {
		t.Fatalf("first create failed: %v", err)
	}
	_, err := svc.Create(context.Background(), req)
	if err == nil {
		t.Fatal("expected duplicate isbn error")
	}
}

func TestServiceRejectBlankTitleAfterTrim(t *testing.T) {
	svc := newTestService()

	_, err := svc.Create(context.Background(), CreateBookRequest{
		Title:     "   ",
		Author:    "nanchu",
		ISBN:      "isbn-blank-title",
		PriceCent: 100,
		Stock:     1,
	})
	if err == nil {
		t.Fatal("expected blank title error")
	}
}

func TestServiceRejectBlankAuthorOnUpdate(t *testing.T) {
	svc := newTestService()

	created, err := svc.Create(context.Background(), CreateBookRequest{
		Title:     "Go Project",
		Author:    "nanchu",
		ISBN:      "isbn-blank-author",
		PriceCent: 100,
		Stock:     1,
	})
	if err != nil {
		t.Fatalf("create book failed: %v", err)
	}

	blankAuthor := "   "
	_, err = svc.Update(context.Background(), created.ID, UpdateBookRequest{Author: &blankAuthor})
	if err == nil {
		t.Fatal("expected blank author error")
	}
}

func newTestService() *Service {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewService(newFakeRepository(), log)
}

type fakeRepository struct {
	nextID uint
	items  map[uint]Book
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		nextID: 1,
		items:  make(map[uint]Book),
	}
}

func (r *fakeRepository) Create(ctx context.Context, item Book) (Book, error) {
	for _, existing := range r.items {
		if existing.ISBN == item.ISBN {
			return Book{}, ErrBookConflict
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

func (r *fakeRepository) GetByID(ctx context.Context, id uint) (Book, error) {
	item, ok := r.items[id]
	if !ok {
		return Book{}, ErrBookNotFound
	}
	return item, nil
}

func (r *fakeRepository) List(ctx context.Context, query ListBooksQuery) ([]Book, int64, error) {
	keyword := strings.ToLower(query.Keyword)
	items := make([]Book, 0, len(r.items))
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
		return []Book{}, total, nil
	}
	end := start + query.PageSize
	if end > len(items) {
		end = len(items)
	}
	return items[start:end], total, nil
}

func (r *fakeRepository) Update(ctx context.Context, item Book) (Book, error) {
	if _, ok := r.items[item.ID]; !ok {
		return Book{}, ErrBookNotFound
	}
	item.UpdatedAt = time.Now()
	r.items[item.ID] = item
	return item, nil
}

func (r *fakeRepository) Delete(ctx context.Context, id uint) error {
	if _, ok := r.items[id]; !ok {
		return ErrBookNotFound
	}
	delete(r.items, id)
	return nil
}
