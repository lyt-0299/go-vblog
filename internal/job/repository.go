package job

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

var ErrNoPendingRun = errors.New("no pending run")

type Repository interface {
	CreateRun(context.Context, *Run) (bool, error)
	GetRun(context.Context, uint) (Run, error)
	Claim(context.Context, string, time.Duration) (Run, error)
	Complete(context.Context, uint, string, uint64, string, []byte, string) error
	AppendLog(context.Context, Log) error
	ListLogs(context.Context, uint, uint64, int) ([]Log, error)
	RequestCancel(context.Context, uint) error
	Seed(context.Context) error
	GetDefinitionByCode(context.Context, string) (Definition, error)
}
type GormRepository struct{ db *gorm.DB }

func NewGormRepository(db *gorm.DB) *GormRepository { return &GormRepository{db: db} }
func (r *GormRepository) CreateRun(ctx context.Context, run *Run) (bool, error) {
	result := r.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "idempotency_key"}}, DoNothing: true}).Create(run)
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 0 {
		if err := r.db.WithContext(ctx).Where("idempotency_key = ?", run.IdempotencyKey).First(run).Error; err != nil {
			return false, err
		}
		return false, nil
	}
	return true, nil
}
func (r *GormRepository) GetRun(ctx context.Context, id uint) (Run, error) {
	var run Run
	err := r.db.WithContext(ctx).First(&run, id).Error
	return run, err
}
func (r *GormRepository) Claim(ctx context.Context, owner string, lease time.Duration) (Run, error) {
	var claimed Run
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var run Run
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("status = ?", StatusPending).Order("id ASC").First(&run).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNoPendingRun
		}
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		until := now.Add(lease)
		result := tx.Model(&Run{}).Where("id = ? AND status = ?", run.ID, StatusPending).Updates(map[string]any{"status": StatusRunning, "owner_id": owner, "attempt": gorm.Expr("attempt + 1"), "fencing_token": gorm.Expr("fencing_token + 1"), "lease_until": until, "started_at": now})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrNoPendingRun
		}
		if err := tx.First(&claimed, run.ID).Error; err != nil {
			return err
		}
		var definition Definition
		if err := tx.First(&definition, claimed.JobID).Error; err != nil {
			return err
		}
		claimed.Executor = definition.Executor
		claimed.TimeoutSeconds = definition.TimeoutSeconds
		return nil
	})
	return claimed, err
}
func (r *GormRepository) Complete(ctx context.Context, id uint, owner string, token uint64, status string, result []byte, failure string) error {
	now := time.Now().UTC()
	update := r.db.WithContext(ctx).Model(&Run{}).Where("id = ? AND owner_id = ? AND fencing_token = ? AND status = ?", id, owner, token, StatusRunning).Updates(map[string]any{"status": status, "result": result, "error": failure, "finished_at": now, "lease_until": nil})
	if update.Error != nil {
		return update.Error
	}
	if update.RowsAffected == 0 {
		return errors.New("job ownership lost")
	}
	return nil
}
func (r *GormRepository) AppendLog(ctx context.Context, entry Log) error {
	return r.db.WithContext(ctx).Create(&entry).Error
}
func (r *GormRepository) ListLogs(ctx context.Context, runID uint, after uint64, limit int) ([]Log, error) {
	var items []Log
	err := r.db.WithContext(ctx).Where("run_id = ? AND seq > ?", runID, after).Order("seq ASC").Limit(limit).Find(&items).Error
	return items, err
}
func (r *GormRepository) RequestCancel(ctx context.Context, id uint) error {
	now := time.Now().UTC()
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&Run{}).Where("id = ? AND status = ?", id, StatusPending).Updates(map[string]any{"status": StatusCanceled, "cancel_requested": true, "finished_at": now}).Error; err != nil {
			return err
		}
		return tx.Model(&Run{}).Where("id = ? AND status = ?", id, StatusRunning).Update("cancel_requested", true).Error
	})
}
func (r *GormRepository) Seed(ctx context.Context) error {
	items := []Definition{{Code: "http_probe", Name: "HTTP 探测", Executor: "http_probe", TimeoutSeconds: 30, MaxRetry: 1}, {Code: "release_pipeline", Name: "发布流水线", Executor: "release_pipeline", TimeoutSeconds: 1200, MaxRetry: 0}}
	for i := range items {
		if err := r.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "code"}}, DoUpdates: clause.AssignmentColumns([]string{"name", "executor", "timeout_seconds", "max_retry"})}).Create(&items[i]).Error; err != nil {
			return err
		}
	}
	return nil
}
func (r *GormRepository) GetDefinitionByCode(ctx context.Context, code string) (Definition, error) {
	var item Definition
	err := r.db.WithContext(ctx).Where("code = ?", code).First(&item).Error
	return item, err
}
