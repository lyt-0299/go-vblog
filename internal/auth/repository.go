package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

var (
	ErrTokenNotFound = errors.New("token not found")
	ErrTokenConflict = errors.New("token already exists")
)

type Repository interface {
	Create(ctx context.Context, item Token) (Token, error)
	GetByHash(ctx context.Context, tokenHash string) (Token, error)
	RevokeByHash(ctx context.Context, tokenHash string, revokedAt time.Time) error
}

type GormRepository struct {
	db *gorm.DB
}

func NewGormRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func (r *GormRepository) Create(ctx context.Context, item Token) (Token, error) {
	if err := r.db.WithContext(ctx).Create(&item).Error; err != nil {
		if isDuplicateKeyError(err) {
			return Token{}, ErrTokenConflict
		}
		return Token{}, fmt.Errorf("create token: %w", err)
	}
	return item, nil
}

func (r *GormRepository) GetByHash(ctx context.Context, tokenHash string) (Token, error) {
	var item Token
	err := r.db.WithContext(ctx).
		Where("token_hash = ?", tokenHash).
		First(&item).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Token{}, ErrTokenNotFound
	}
	if err != nil {
		return Token{}, fmt.Errorf("get token by hash: %w", err)
	}
	return item, nil
}

func (r *GormRepository) RevokeByHash(ctx context.Context, tokenHash string, revokedAt time.Time) error {
	result := r.db.WithContext(ctx).
		Model(&Token{}).
		Where("token_hash = ? AND revoked_at IS NULL", tokenHash).
		Update("revoked_at", revokedAt)
	if result.Error != nil {
		return fmt.Errorf("revoke token: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrTokenNotFound
	}
	return nil
}

func isDuplicateKeyError(err error) bool {
	var mysqlErr *mysqlDriver.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}
