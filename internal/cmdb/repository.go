package cmdb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

var (
	ErrHostNotFound = errors.New("host not found")
	ErrHostConflict = errors.New("host version conflict")
)

type HostFilter struct {
	Keyword      string
	Status       string
	Environments []string
	Page         int
	Size         int
}

type Repository interface {
	CreateHost(context.Context, *Host) error
	CreateHosts(context.Context, []Host) error
	GetHost(context.Context, uint) (Host, error)
	ListHosts(context.Context, HostFilter) ([]Host, int64, error)
	UpdateHost(context.Context, Host, uint, map[string]any, []AssetChange) (Host, error)
	UpsertDiscoveredHost(context.Context, DiscoveredHost) (bool, error)
	CreateSyncRun(context.Context, *SyncRun) error
	FinishSyncRun(context.Context, *SyncRun) error
}

type GormRepository struct{ db *gorm.DB }

func NewGormRepository(db *gorm.DB) *GormRepository { return &GormRepository{db: db} }

func (r *GormRepository) CreateHost(ctx context.Context, item *Host) error {
	return r.db.WithContext(ctx).Create(item).Error
}

func (r *GormRepository) CreateHosts(ctx context.Context, items []Host) error {
	if len(items) == 0 {
		return nil
	}
	// 单条批次使用同一事务；任一唯一键/数据库错误都会回滚整批。
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Create(&items).Error
	})
}

func (r *GormRepository) GetHost(ctx context.Context, id uint) (Host, error) {
	var item Host
	err := r.db.WithContext(ctx).First(&item, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Host{}, ErrHostNotFound
	}
	return item, err
}

func (r *GormRepository) ListHosts(ctx context.Context, filter HostFilter) ([]Host, int64, error) {
	// 空范围表示看不到任何资产。若直接省略 WHERE，会把“无范围”错误地放大成“全量”。
	if len(filter.Environments) == 0 {
		return []Host{}, 0, nil
	}
	db := r.db.WithContext(ctx).Model(&Host{})
	if !(len(filter.Environments) == 1 && filter.Environments[0] == "*") {
		db = db.Where("environment IN ?", filter.Environments)
	}
	if filter.Keyword != "" {
		like := "%" + filter.Keyword + "%"
		db = db.Where("hostname LIKE ? OR private_ip LIKE ? OR external_id LIKE ?", like, like, like)
	}
	if filter.Status != "" {
		db = db.Where("status = ?", filter.Status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []Host
	err := db.Order("id DESC").Offset((filter.Page - 1) * filter.Size).Limit(filter.Size).Find(&items).Error
	return items, total, err
}

func (r *GormRepository) UpdateHost(ctx context.Context, old Host, version uint, fields map[string]any, changes []AssetChange) (Host, error) {
	returnItem := old
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		fields["version"] = gorm.Expr("version + 1")
		result := tx.Model(&Host{}).Where("id = ? AND version = ?", old.ID, version).Updates(fields)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrHostConflict
		}
		if len(changes) > 0 {
			if err := tx.Create(&changes).Error; err != nil {
				return err
			}
		}
		return tx.First(&returnItem, old.ID).Error
	})
	return returnItem, err
}

func (r *GormRepository) UpsertDiscoveredHost(ctx context.Context, item DiscoveredHost) (bool, error) {
	var existing Host
	err := r.db.WithContext(ctx).Where("provider = ? AND account = ? AND region = ? AND external_id = ?", item.Provider, item.Account, item.Region, item.ExternalID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		host := Host{Provider: item.Provider, Account: item.Account, Region: item.Region, ExternalID: item.ExternalID, Hostname: item.Hostname, PrivateIP: item.PrivateIP, PublicIP: item.PublicIP, OS: item.OS, Environment: "unassigned", Status: HostStatusActive, LastSeenAt: &item.SeenAt}
		return true, r.db.WithContext(ctx).Create(&host).Error
	}
	if err != nil {
		return false, err
	}
	updates := map[string]any{"hostname": item.Hostname, "private_ip": item.PrivateIP, "public_ip": item.PublicIP, "os": item.OS, "last_seen_at": item.SeenAt, "version": gorm.Expr("version + 1")}
	return false, r.db.WithContext(ctx).Model(&Host{}).Where("id = ?", existing.ID).Updates(updates).Error
}

func (r *GormRepository) CreateSyncRun(ctx context.Context, run *SyncRun) error {
	return r.db.WithContext(ctx).Create(run).Error
}

func (r *GormRepository) FinishSyncRun(ctx context.Context, run *SyncRun) error {
	return r.db.WithContext(ctx).Model(&SyncRun{}).Where("id = ?", run.ID).Updates(map[string]any{"status": run.Status, "pages": run.Pages, "discovered": run.Discovered, "created": run.Created, "updated": run.Updated, "failed": run.Failed, "error": run.Error, "finished_at": run.FinishedAt}).Error
}

func NewChange(assetID, operatorID uint, requestID, field, oldValue, newValue string) AssetChange {
	return AssetChange{AssetType: "host", AssetID: assetID, OperatorID: operatorID, RequestID: requestID, Field: field, OldValue: oldValue, NewValue: newValue, ChangedAt: time.Now().UTC()}
}

func formatUint(value uint) string { return fmt.Sprintf("%d", value) }
