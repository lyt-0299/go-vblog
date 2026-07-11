package blog

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

var ErrBlogNotFound = errors.New("blog not found")

type Repository interface {
	Create(ctx context.Context, item Blog) (Blog, error)
	GetByID(ctx context.Context, id uint) (Blog, error)
	List(ctx context.Context, filter BlogListFilter) ([]Blog, int64, error)
	UpdateFields(ctx context.Context, id uint, fields map[string]any) (Blog, error)
	Delete(ctx context.Context, id uint) error
}

type BlogListFilter struct {
	Keyword      string
	Status       string
	AuthorID     uint
	CategoryID   uint
	ViewerUserID uint
	Page         int
	PageSize     int
}

type GormRepository struct {
	db *gorm.DB
}

func NewGormRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func (r *GormRepository) Create(ctx context.Context, item Blog) (Blog, error) {
	if err := r.db.WithContext(ctx).Create(&item).Error; err != nil {
		return Blog{}, fmt.Errorf("create blog: %w", err)
	}
	return r.GetByID(ctx, item.ID)
}

func (r *GormRepository) GetByID(ctx context.Context, id uint) (Blog, error) {
	var item Blog
	err := r.db.WithContext(ctx).
		Preload("Author").
		First(&item, id).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Blog{}, ErrBlogNotFound
	}
	if err != nil {
		return Blog{}, fmt.Errorf("get blog by id: %w", err)
	}
	return item, nil
}

func (r *GormRepository) List(ctx context.Context, filter BlogListFilter) ([]Blog, int64, error) {
	// 可见性条件必须进入 SQL，否则先分页再过滤会导致 total 和 items 不一致。
	db := r.db.WithContext(ctx).
		Model(&Blog{}).
		Preload("Author").
		Where("status = ? OR author_id = ?", StatusPublished, filter.ViewerUserID)

	if filter.Keyword != "" {
		keyword := "%" + strings.ToLower(filter.Keyword) + "%"
		db = db.Where("lower(title) LIKE ? OR lower(summary) LIKE ?", keyword, keyword)
	}
	if filter.Status != "" {
		db = db.Where("status = ?", filter.Status)
	}
	if filter.AuthorID > 0 {
		db = db.Where("author_id = ?", filter.AuthorID)
	}
	if filter.CategoryID > 0 {
		db = db.Where("category_id = ?", filter.CategoryID)
	}

	var total int64
	// Count 在 Offset/Limit 之前执行，得到符合全部过滤条件的总记录数。
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count blogs: %w", err)
	}

	var items []Blog
	offset := (filter.Page - 1) * filter.PageSize
	if err := db.
		Order("created_at DESC, id DESC").
		Offset(offset).
		Limit(filter.PageSize).
		Find(&items).
		Error; err != nil {
		return nil, 0, fmt.Errorf("list blogs: %w", err)
	}
	return items, total, nil
}

func (r *GormRepository) UpdateFields(ctx context.Context, id uint, fields map[string]any) (Blog, error) {
	// map Updates 会写入空字符串等零值，适合实现 PATCH 的“明确清空”语义。
	result := r.db.WithContext(ctx).
		Model(&Blog{}).
		Where("id = ?", id).
		Updates(fields)
	if result.Error != nil {
		return Blog{}, fmt.Errorf("update blog: %w", result.Error)
	}
	return r.GetByID(ctx, id)
}

func (r *GormRepository) Delete(ctx context.Context, id uint) error {
	// Blog 含 gorm.DeletedAt，因此 Delete 默认执行软删除而不是物理删除。
	result := r.db.WithContext(ctx).Delete(&Blog{}, id)
	if result.Error != nil {
		return fmt.Errorf("delete blog: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrBlogNotFound
	}
	return nil
}
