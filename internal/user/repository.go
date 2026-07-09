package user

import (
	"context"
	"errors"
	"fmt"
	"strings"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

var (
	ErrUserNotFound = errors.New("user not found")
	ErrUserConflict = errors.New("user already exists")
)

type Repository interface {
	Create(ctx context.Context, item User) (User, error)
	GetByID(ctx context.Context, id uint) (User, error)
	GetByUsername(ctx context.Context, username string) (User, error)
	List(ctx context.Context, query ListUsersQuery) ([]User, int64, error)
	Update(ctx context.Context, item User) (User, error)
	ChangeStatus(ctx context.Context, id uint, status string) (User, error)
	ExistsUsername(ctx context.Context, username string) (bool, error)
}

type GormRepository struct {
	db *gorm.DB
}

func NewGormRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func (r *GormRepository) Create(ctx context.Context, item User) (User, error) {
	if err := r.db.WithContext(ctx).Create(&item).Error; err != nil {
		if isDuplicateKeyError(err) {
			return User{}, ErrUserConflict
		}
		return User{}, fmt.Errorf("create user: %w", err)
	}
	return item, nil
}

func (r *GormRepository) GetByID(ctx context.Context, id uint) (User, error) {
	var item User
	err := r.db.WithContext(ctx).First(&item, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("get user by id: %w", err)
	}
	return item, nil
}

func (r *GormRepository) GetByUsername(ctx context.Context, username string) (User, error) {
	var item User
	err := r.db.WithContext(ctx).Where("username = ?", username).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("get user by username: %w", err)
	}
	return item, nil
}

func (r *GormRepository) List(ctx context.Context, query ListUsersQuery) ([]User, int64, error) {
	db := r.db.WithContext(ctx).Model(&User{})
	if query.Keyword != "" {
		keyword := "%" + strings.ToLower(query.Keyword) + "%"
		db = db.Where("lower(username) LIKE ? OR lower(display_name) LIKE ? OR lower(email) LIKE ?", keyword, keyword, keyword)
	}
	if query.Status != "" {
		db = db.Where("status = ?", query.Status)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count users: %w", err)
	}

	var items []User
	offset := (query.Page - 1) * query.PageSize
	if err := db.Order("id DESC").Offset(offset).Limit(query.PageSize).Find(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("list users: %w", err)
	}
	return items, total, nil
}

func (r *GormRepository) Update(ctx context.Context, item User) (User, error) {
	if err := r.db.WithContext(ctx).Save(&item).Error; err != nil {
		if isDuplicateKeyError(err) {
			return User{}, ErrUserConflict
		}
		return User{}, fmt.Errorf("update user: %w", err)
	}
	return item, nil
}

func (r *GormRepository) ChangeStatus(ctx context.Context, id uint, status string) (User, error) {
	item, err := r.GetByID(ctx, id)
	if err != nil {
		return User{}, err
	}
	item.Status = status
	if err := r.db.WithContext(ctx).Save(&item).Error; err != nil {
		return User{}, fmt.Errorf("change user status: %w", err)
	}
	return item, nil
}

func (r *GormRepository) ExistsUsername(ctx context.Context, username string) (bool, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&User{}).Where("username = ?", username).Count(&count).Error; err != nil {
		return false, fmt.Errorf("check username exists: %w", err)
	}
	return count > 0, nil
}

func isDuplicateKeyError(err error) bool {
	var mysqlErr *mysqlDriver.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}
