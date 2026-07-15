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
	ErrRefreshReused = errors.New("refresh token already used")
)

type Repository interface {
	Create(ctx context.Context, item Token) (Token, error)
	GetByHash(ctx context.Context, tokenHash string) (Token, error)
	RevokeByHash(ctx context.Context, tokenHash string, revokedAt time.Time) error
}

// SessionRepository adds atomic refresh rotation and session-family revocation.
// Service tests use a synchronized fake; GormRepository uses one DB transaction.
type SessionRepository interface {
	Repository
	RotateRefresh(ctx context.Context, currentHash string, revokedAt time.Time, access Token, refresh Token) (Token, Token, error)
	RevokeFamily(ctx context.Context, familyID string, revokedAt time.Time) error
	RevokeSession(ctx context.Context, sessionID string, revokedAt time.Time) error
	RevokeUserSessions(ctx context.Context, userID uint, revokedAt time.Time) error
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

func (r *GormRepository) RotateRefresh(ctx context.Context, currentHash string, revokedAt time.Time, access Token, refresh Token) (Token, Token, error) {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&Token{}).
			Where("token_hash = ? AND type = ? AND revoked_at IS NULL", currentHash, TokenTypeRefresh).
			Update("revoked_at", revokedAt)
		if result.Error != nil {
			return fmt.Errorf("consume refresh token: %w", result.Error)
		}
		if result.RowsAffected != 1 {
			return ErrRefreshReused
		}
		if err := tx.Create(&access).Error; err != nil {
			return fmt.Errorf("create rotated access token: %w", err)
		}
		if err := tx.Create(&refresh).Error; err != nil {
			return fmt.Errorf("create rotated refresh token: %w", err)
		}
		return nil
	})
	if err != nil {
		return Token{}, Token{}, err
	}
	return access, refresh, nil
}

func (r *GormRepository) RevokeFamily(ctx context.Context, familyID string, revokedAt time.Time) error {
	return r.revokeWhere(ctx, "family_id = ?", familyID, revokedAt)
}

func (r *GormRepository) RevokeSession(ctx context.Context, sessionID string, revokedAt time.Time) error {
	return r.revokeWhere(ctx, "session_id = ?", sessionID, revokedAt)
}

func (r *GormRepository) RevokeUserSessions(ctx context.Context, userID uint, revokedAt time.Time) error {
	return r.revokeWhere(ctx, "user_id = ?", userID, revokedAt)
}

func (r *GormRepository) revokeWhere(ctx context.Context, predicate string, value any, revokedAt time.Time) error {
	if err := r.db.WithContext(ctx).Model(&Token{}).
		Where(predicate+" AND revoked_at IS NULL", value).
		Update("revoked_at", revokedAt).Error; err != nil {
		return fmt.Errorf("revoke token sessions: %w", err)
	}
	return nil
}

func isDuplicateKeyError(err error) bool {
	var mysqlErr *mysqlDriver.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}
