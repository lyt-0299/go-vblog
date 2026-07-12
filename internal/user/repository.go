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
	// Service 只依赖这组数据访问合同；生产由 GormRepository 实现，单元测试由 fakeRepository 实现。
	Create(ctx context.Context, item User) (User, error)
	GetByID(ctx context.Context, id uint) (User, error)
	GetByUsername(ctx context.Context, username string) (User, error)
	List(ctx context.Context, query ListUsersQuery) ([]User, int64, error)
	Update(ctx context.Context, item User) (User, error)
	ChangeStatus(ctx context.Context, id uint, status string) (User, error)
	ExistsUsername(ctx context.Context, username string) (bool, error)
}

type GormRepository struct {
	// db 由应用启动层注入；*gorm.DB 内部复用数据库连接池。
	db *gorm.DB
}

func NewGormRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func (r *GormRepository) Create(ctx context.Context, item User) (User, error) {
	// ctx 从 Handler 经 Service 传入；WithContext 把取消和 deadline 继续传给数据库驱动。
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
	// username 是 Service 清洗后的登录名；占位符参数避免手工拼接 SQL。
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
	// query 是 Handler 绑定后的分页/筛选 DTO；db 保存公共条件供 Count 和 Find 复用。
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
