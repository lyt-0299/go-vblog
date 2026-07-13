package release

import (
	"context"
	"errors"
	"gorm.io/gorm"
)

var ErrReleaseConflict = errors.New("release state conflict")

type Repository interface {
	Create(context.Context, *Release) error
	Get(context.Context, uint) (Release, error)
	Approve(context.Context, Release, Approval, string) error
	BindJob(context.Context, uint, string, uint) error
	SaveDeployment(context.Context, *DeploymentRecord) error
	SetDeploymentResourceVersion(context.Context, uint, string) error
	Transition(context.Context, uint, string, string, string) error
}
type GormRepository struct{ db *gorm.DB }

func NewGormRepository(db *gorm.DB) *GormRepository { return &GormRepository{db: db} }
func (r *GormRepository) Create(ctx context.Context, item *Release) error {
	return r.db.WithContext(ctx).Create(item).Error
}
func (r *GormRepository) Get(ctx context.Context, id uint) (Release, error) {
	var item Release
	err := r.db.WithContext(ctx).First(&item, id).Error
	return item, err
}
func (r *GormRepository) Approve(ctx context.Context, item Release, approval Approval, next string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&approval).Error; err != nil {
			return err
		}
		result := tx.Model(&Release{}).Where("id = ? AND status = ?", item.ID, item.Status).Update("status", next)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrReleaseConflict
		}
		return nil
	})
}
func (r *GormRepository) BindJob(ctx context.Context, id uint, from string, jobRunID uint) error {
	result := r.db.WithContext(ctx).Model(&Release{}).Where("id = ? AND status = ?", id, from).Updates(map[string]any{"status": StatusDeploying, "job_run_id": jobRunID})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrReleaseConflict
	}
	return nil
}
func (r *GormRepository) SaveDeployment(ctx context.Context, item *DeploymentRecord) error {
	return r.db.WithContext(ctx).Create(item).Error
}
func (r *GormRepository) SetDeploymentResourceVersion(ctx context.Context, id uint, resourceVersion string) error {
	return r.db.WithContext(ctx).Model(&DeploymentRecord{}).Where("id = ?", id).Update("resource_version", resourceVersion).Error
}
func (r *GormRepository) Transition(ctx context.Context, id uint, from, to, failure string) error {
	if err := ValidateTransition(from, to); err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Model(&Release{}).
		Where("id = ? AND status = ?", id, from).
		Updates(map[string]any{"status": to, "failure": failure})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrReleaseConflict
	}
	return nil
}
