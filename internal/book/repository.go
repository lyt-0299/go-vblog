package book

import (
	"context"
	"errors"
	"fmt"
	"strings"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

var (
	ErrBookNotFound = errors.New("book not found")
	ErrBookConflict = errors.New("book already exists")
)

type Repository interface {
	Create(ctx context.Context, item Book) (Book, error)
	GetByID(ctx context.Context, id uint) (Book, error)
	List(ctx context.Context, query ListBooksQuery) ([]Book, int64, error)
	Update(ctx context.Context, item Book) (Book, error)
	Delete(ctx context.Context, id uint) error
}

type GormRepository struct {
	db *gorm.DB
}

func NewGormRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func (r *GormRepository) Create(ctx context.Context, item Book) (Book, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&Book{}).Where("isbn = ?", item.ISBN).Count(&count).Error; err != nil {
		return Book{}, fmt.Errorf("check isbn exists: %w", err)
	}
	if count > 0 {
		return Book{}, ErrBookConflict
	}

	if err := r.db.WithContext(ctx).Create(&item).Error; err != nil {
		if isDuplicateKeyError(err) {
			return Book{}, ErrBookConflict
		}
		return Book{}, fmt.Errorf("create book: %w", err)
	}
	return item, nil
}

func (r *GormRepository) GetByID(ctx context.Context, id uint) (Book, error) {
	var item Book
	err := r.db.WithContext(ctx).First(&item, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Book{}, ErrBookNotFound
	}
	if err != nil {
		return Book{}, fmt.Errorf("get book by id: %w", err)
	}
	return item, nil
}

func (r *GormRepository) List(ctx context.Context, query ListBooksQuery) ([]Book, int64, error) {
	db := r.db.WithContext(ctx).Model(&Book{})
	if query.Keyword != "" {
		keyword := "%" + strings.ToLower(query.Keyword) + "%"
		db = db.Where("lower(title) LIKE ? OR lower(author) LIKE ? OR lower(isbn) LIKE ?", keyword, keyword, keyword)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count books: %w", err)
	}

	var items []Book
	offset := (query.Page - 1) * query.PageSize
	if err := db.Order("id DESC").Offset(offset).Limit(query.PageSize).Find(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("list books: %w", err)
	}
	return items, total, nil
}

func (r *GormRepository) Update(ctx context.Context, item Book) (Book, error) {
	if err := r.db.WithContext(ctx).Save(&item).Error; err != nil {
		if isDuplicateKeyError(err) {
			return Book{}, ErrBookConflict
		}
		return Book{}, fmt.Errorf("update book: %w", err)
	}
	return item, nil
}

func (r *GormRepository) Delete(ctx context.Context, id uint) error {
	result := r.db.WithContext(ctx).Delete(&Book{}, id)
	if result.Error != nil {
		return fmt.Errorf("delete book: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrBookNotFound
	}
	return nil
}

func isDuplicateKeyError(err error) bool {
	var mysqlErr *mysqlDriver.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}
