package book

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"vblog-stage1-book-api/internal/pkg/apperror"
)

const (
	DefaultPage     = 1
	DefaultPageSize = 10
	MaxPageSize     = 100
)

type Service struct {
	repo Repository
	log  *slog.Logger
}

func NewService(repo Repository, log *slog.Logger) *Service {
	return &Service{
		repo: repo,
		log:  log,
	}
}

func (s *Service) Create(ctx context.Context, req CreateBookRequest) (BookResponse, error) {
	title := strings.TrimSpace(req.Title)
	author := strings.TrimSpace(req.Author)
	isbn := strings.TrimSpace(req.ISBN)
	if err := validateCreateBookInput(title, author, isbn, req.PriceCent, req.Stock); err != nil {
		return BookResponse{}, err
	}

	item := Book{
		Title:     title,
		Author:    author,
		ISBN:      isbn,
		PriceCent: req.PriceCent,
		Stock:     req.Stock,
	}

	created, err := s.repo.Create(ctx, item)
	if err != nil {
		if errors.Is(err, ErrBookConflict) {
			return BookResponse{}, apperror.Conflict("book isbn already exists")
		}
		return BookResponse{}, err
	}

	s.log.Info("book created", "id", created.ID, "title", created.Title)
	return created.ToResponse(), nil
}

func (s *Service) Get(ctx context.Context, id uint) (BookResponse, error) {
	item, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return BookResponse{}, mapRepoError(err)
	}
	return item.ToResponse(), nil
}

func (s *Service) List(ctx context.Context, query ListBooksQuery) (ListBooksResponse, error) {
	query.Page = normalizePage(query.Page)
	query.PageSize = normalizePageSize(query.PageSize)

	items, total, err := s.repo.List(ctx, query)
	if err != nil {
		return ListBooksResponse{}, err
	}

	result := make([]BookResponse, 0, len(items))
	for _, item := range items {
		result = append(result, item.ToResponse())
	}

	return ListBooksResponse{
		Items:    result,
		Total:    total,
		Page:     query.Page,
		PageSize: query.PageSize,
	}, nil
}

func (s *Service) Update(ctx context.Context, id uint, req UpdateBookRequest) (BookResponse, error) {
	item, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return BookResponse{}, mapRepoError(err)
	}

	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" {
			return BookResponse{}, apperror.BadRequest("title is required")
		}
		item.Title = title
	}
	if req.Author != nil {
		author := strings.TrimSpace(*req.Author)
		if author == "" {
			return BookResponse{}, apperror.BadRequest("author is required")
		}
		item.Author = author
	}
	if req.PriceCent != nil {
		if *req.PriceCent < 0 {
			return BookResponse{}, apperror.BadRequest("price_cent must be greater than or equal to 0")
		}
		item.PriceCent = *req.PriceCent
	}
	if req.Stock != nil {
		if *req.Stock < 0 {
			return BookResponse{}, apperror.BadRequest("stock must be greater than or equal to 0")
		}
		item.Stock = *req.Stock
	}

	updated, err := s.repo.Update(ctx, item)
	if err != nil {
		return BookResponse{}, mapRepoError(err)
	}

	s.log.Info("book updated", "id", updated.ID)
	return updated.ToResponse(), nil
}

func (s *Service) Delete(ctx context.Context, id uint) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return mapRepoError(err)
	}
	s.log.Info("book deleted", "id", id)
	return nil
}

func mapRepoError(err error) error {
	if errors.Is(err, ErrBookNotFound) {
		return apperror.NotFound("book not found")
	}
	if errors.Is(err, ErrBookConflict) {
		return apperror.Conflict("book isbn already exists")
	}
	return err
}

func normalizePage(page int) int {
	if page <= 0 {
		return DefaultPage
	}
	return page
}

func normalizePageSize(pageSize int) int {
	if pageSize <= 0 {
		return DefaultPageSize
	}
	if pageSize > MaxPageSize {
		return MaxPageSize
	}
	return pageSize
}

func validateCreateBookInput(title, author, isbn string, priceCent, stock int) error {
	if title == "" {
		return apperror.BadRequest("title is required")
	}
	if author == "" {
		return apperror.BadRequest("author is required")
	}
	if isbn == "" {
		return apperror.BadRequest("isbn is required")
	}
	if len([]rune(isbn)) < 6 {
		return apperror.BadRequest("isbn length must be at least 6")
	}
	if priceCent < 0 {
		return apperror.BadRequest("price_cent must be greater than or equal to 0")
	}
	if stock < 0 {
		return apperror.BadRequest("stock must be greater than or equal to 0")
	}
	return nil
}
