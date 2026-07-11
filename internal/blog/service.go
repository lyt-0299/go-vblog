package blog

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
	// repo 由 main.go 注入；运行时是 GormRepository，单元测试中可替换成 fake。
	repo Repository
	log  *slog.Logger
}

func NewService(repo Repository, log *slog.Logger) *Service {
	return &Service{
		repo: repo,
		log:  log,
	}
}

func (s *Service) Create(ctx context.Context, actorID uint, req CreateBlogRequest) (BlogResponse, error) {
	title := strings.TrimSpace(req.Title)
	content := strings.TrimSpace(req.Content)
	summary := strings.TrimSpace(req.Summary)
	status := normalizeStatus(req.Status)
	if err := validateBlogContent(title, content, summary, status); err != nil {
		return BlogResponse{}, err
	}

	// 作者只能使用认证上下文里的 actorID，不能相信客户端提交的用户 ID。
	item := Blog{
		Title:      title,
		Content:    content,
		Summary:    summary,
		Status:     status,
		AuthorID:   actorID,
		CategoryID: req.CategoryID,
	}
	created, err := s.repo.Create(ctx, item)
	if err != nil {
		return BlogResponse{}, err
	}

	s.log.Info("blog created", "id", created.ID, "author_id", actorID, "status", created.Status)
	return created.ToResponse(), nil
}

func (s *Service) List(ctx context.Context, actorID uint, req QueryBlogRequest) (ListBlogsResponse, error) {
	filter := BlogListFilter{
		Keyword:      strings.TrimSpace(req.Keyword),
		Status:       strings.TrimSpace(req.Status),
		AuthorID:     req.AuthorID,
		CategoryID:   req.CategoryID,
		ViewerUserID: actorID,
		Page:         normalizePage(req.Page),
		PageSize:     normalizePageSize(req.PageSize),
	}
	if filter.Status != "" && !isValidStatus(filter.Status) {
		return ListBlogsResponse{}, apperror.BadRequest("invalid blog status")
	}

	items, total, err := s.repo.List(ctx, filter)
	if err != nil {
		return ListBlogsResponse{}, err
	}

	result := make([]BlogResponse, 0, len(items))
	for _, item := range items {
		result = append(result, item.ToResponse())
	}
	return ListBlogsResponse{
		Items:    result,
		Total:    total,
		Page:     filter.Page,
		PageSize: filter.PageSize,
	}, nil
}

func (s *Service) Get(ctx context.Context, actorID uint, id uint) (BlogResponse, error) {
	item, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return BlogResponse{}, mapRepoError(err)
	}
	if !canRead(actorID, item) {
		return BlogResponse{}, apperror.Forbidden("blog is not allowed to access")
	}
	return item.ToResponse(), nil
}

func (s *Service) Update(ctx context.Context, actorID uint, id uint, req UpdateBlogRequest) (BlogResponse, error) {
	item, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return BlogResponse{}, mapRepoError(err)
	}
	if !canWrite(actorID, item) {
		return BlogResponse{}, apperror.Forbidden("blog is not allowed to update")
	}

	title := strings.TrimSpace(req.Title)
	content := strings.TrimSpace(req.Content)
	summary := strings.TrimSpace(req.Summary)
	status := strings.TrimSpace(req.Status)
	if err := validateBlogContent(title, content, summary, status); err != nil {
		return BlogResponse{}, err
	}

	updated, err := s.repo.UpdateFields(ctx, id, map[string]any{
		"title":       title,
		"content":     content,
		"summary":     summary,
		"status":      status,
		"category_id": req.CategoryID,
	})
	if err != nil {
		return BlogResponse{}, mapRepoError(err)
	}

	s.log.Info("blog updated", "id", updated.ID, "author_id", actorID)
	return updated.ToResponse(), nil
}

func (s *Service) Patch(ctx context.Context, actorID uint, id uint, req PatchBlogRequest) (BlogResponse, error) {
	item, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return BlogResponse{}, mapRepoError(err)
	}
	if !canWrite(actorID, item) {
		return BlogResponse{}, apperror.Forbidden("blog is not allowed to update")
	}

	// 只把客户端明确提交的字段放进 map，未提交字段不会被覆盖。
	fields := make(map[string]any)
	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" {
			return BlogResponse{}, apperror.BadRequest("title is required")
		}
		fields["title"] = title
	}
	if req.Content != nil {
		content := strings.TrimSpace(*req.Content)
		if content == "" {
			return BlogResponse{}, apperror.BadRequest("content is required")
		}
		fields["content"] = content
	}
	if req.Summary != nil {
		summary := strings.TrimSpace(*req.Summary)
		if len([]rune(summary)) > 512 {
			return BlogResponse{}, apperror.BadRequest("summary length must be less than or equal to 512")
		}
		fields["summary"] = summary
	}
	if req.Status != nil {
		status := strings.TrimSpace(*req.Status)
		if !isValidStatus(status) {
			return BlogResponse{}, apperror.BadRequest("invalid blog status")
		}
		fields["status"] = status
	}
	if req.CategoryID != nil {
		fields["category_id"] = req.CategoryID
	}
	if len(fields) == 0 {
		return BlogResponse{}, apperror.BadRequest("no fields to update")
	}

	updated, err := s.repo.UpdateFields(ctx, id, fields)
	if err != nil {
		return BlogResponse{}, mapRepoError(err)
	}

	s.log.Info("blog patched", "id", updated.ID, "author_id", actorID)
	return updated.ToResponse(), nil
}

func (s *Service) Delete(ctx context.Context, actorID uint, id uint) error {
	item, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return mapRepoError(err)
	}
	if !canWrite(actorID, item) {
		return apperror.Forbidden("blog is not allowed to delete")
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return mapRepoError(err)
	}

	s.log.Info("blog deleted", "id", id, "author_id", actorID)
	return nil
}

func validateBlogContent(title string, content string, summary string, status string) error {
	if title == "" {
		return apperror.BadRequest("title is required")
	}
	if len([]rune(title)) > 128 {
		return apperror.BadRequest("title length must be less than or equal to 128")
	}
	if content == "" {
		return apperror.BadRequest("content is required")
	}
	if len([]rune(summary)) > 512 {
		return apperror.BadRequest("summary length must be less than or equal to 512")
	}
	if !isValidStatus(status) {
		return apperror.BadRequest("invalid blog status")
	}
	return nil
}

func normalizeStatus(status string) string {
	status = strings.TrimSpace(status)
	if status == "" {
		return StatusDraft
	}
	return status
}

func isValidStatus(status string) bool {
	switch status {
	case StatusDraft, StatusPublished, StatusArchived:
		return true
	default:
		return false
	}
}

func canRead(actorID uint, item Blog) bool {
	return item.Status == StatusPublished || item.AuthorID == actorID
}

func canWrite(actorID uint, item Blog) bool {
	return item.AuthorID == actorID
}

func mapRepoError(err error) error {
	if errors.Is(err, ErrBlogNotFound) {
		return apperror.NotFound("blog not found")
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
