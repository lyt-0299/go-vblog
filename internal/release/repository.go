package release

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

var (
	ErrNotFound = errors.New("release not found")
	ErrConflict = errors.New("release state conflict")
)

type Filter struct {
	Environments []string
	Status       string
	Page         int
	Size         int
}

type Repository interface {
	Create(context.Context, *Release) error
	Get(context.Context, uint) (Release, error)
	GetApproval(context.Context, uint) (*Approval, error)
	List(context.Context, Filter) ([]Release, int64, error)
	Decide(context.Context, Release, Approval, string) error
	BindRun(context.Context, uint, uint) error
}

type GormRepository struct{ db *gorm.DB }

func NewGormRepository(db *gorm.DB) *GormRepository { return &GormRepository{db: db} }

func (r *GormRepository) Create(ctx context.Context, item *Release) error {
	if err := r.db.WithContext(ctx).Create(item).Error; err != nil {
		return fmt.Errorf("create release: %w", err)
	}
	return nil
}

func (r *GormRepository) Get(ctx context.Context, id uint) (Release, error) {
	var item Release
	if err := r.db.WithContext(ctx).First(&item, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Release{}, ErrNotFound
		}
		return Release{}, fmt.Errorf("get release: %w", err)
	}
	return item, nil
}

func (r *GormRepository) GetApproval(ctx context.Context, releaseID uint) (*Approval, error) {
	var item Approval
	if err := r.db.WithContext(ctx).Where("release_id = ?", releaseID).First(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("get release approval: %w", err)
	}
	return &item, nil
}

func (r *GormRepository) List(ctx context.Context, filter Filter) ([]Release, int64, error) {
	if len(filter.Environments) == 0 {
		return []Release{}, 0, nil
	}
	db := r.db.WithContext(ctx).Model(&Release{})
	if !containsWildcard(filter.Environments) {
		db = db.Where("environment IN ?", filter.Environments)
	}
	if filter.Status != "" {
		db = db.Where("status = ?", filter.Status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count releases: %w", err)
	}
	var items []Release
	if err := db.Order("id DESC").Offset((filter.Page - 1) * filter.Size).
		Limit(filter.Size).Find(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("list releases: %w", err)
	}
	return items, total, nil
}

func (r *GormRepository) Decide(
	ctx context.Context,
	item Release,
	approval Approval,
	next string,
) error {
	if err := ValidateTransition(item.Status, next); err != nil {
		return err
	}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&approval).Error; err != nil {
			return err
		}
		result := tx.Model(&Release{}).
			Where("id = ? AND status = ?", item.ID, StatusPendingApproval).
			Update("status", next)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrConflict
		}
		return nil
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrConflict
	}
	if err != nil {
		return fmt.Errorf("save release decision: %w", err)
	}
	return nil
}

func (r *GormRepository) BindRun(ctx context.Context, releaseID uint, runID uint) error {
	if err := ValidateTransition(StatusApproved, StatusSubmitted); err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Model(&Release{}).
		Where("id = ? AND status = ? AND pipeline_run_id IS NULL", releaseID, StatusApproved).
		Updates(map[string]any{"status": StatusSubmitted, "pipeline_run_id": runID})
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrDuplicatedKey) {
			return ErrConflict
		}
		return fmt.Errorf("bind pipeline run: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return ErrConflict
	}
	return nil
}

func containsWildcard(values []string) bool {
	for _, value := range values {
		if value == "*" {
			return true
		}
	}
	return false
}
