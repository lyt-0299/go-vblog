package cmdb

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

var (
	ErrHostNotFound      = errors.New("host not found")
	ErrHostConflict      = errors.New("host version conflict")
	ErrHostAlreadyExists = errors.New("host already exists")
)

type HostFilter struct {
	Keyword      string
	Status       string
	Environments []string
	Page         int
	PageSize     int
}

type HostRepository interface {
	CreateHost(context.Context, *Host) error
	CreateHosts(context.Context, []Host) error
	GetHost(context.Context, uint) (Host, error)
	ListHosts(context.Context, HostFilter) ([]Host, int64, error)
	UpdateHost(context.Context, Host, uint, map[string]any, []AssetChange) (Host, error)
}

type SyncRepository interface {
	UpsertDiscoveredHost(context.Context, DiscoveredHost) (bool, error)
	CreateSyncRun(context.Context, *SyncRun) error
	FinishSyncRun(context.Context, *SyncRun) error
}

type GormRepository struct{ db *gorm.DB }

var _ HostRepository = (*GormRepository)(nil)
var _ SyncRepository = (*GormRepository)(nil)

func NewGormRepository(db *gorm.DB) *GormRepository { return &GormRepository{db: db} }

func (r *GormRepository) CreateHost(ctx context.Context, item *Host) error {
	if err := r.db.WithContext(ctx).Create(item).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrHostAlreadyExists
		}
		return fmt.Errorf("create host: %w", err)
	}
	return nil
}

func (r *GormRepository) CreateHosts(ctx context.Context, items []Host) error {
	if len(items) == 0 {
		return nil
	}
	// 单条批次使用同一事务；任一唯一键/数据库错误都会回滚整批。
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Create(&items).Error
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrHostAlreadyExists
	}
	if err != nil {
		return fmt.Errorf("create hosts: %w", err)
	}
	return nil
}

func (r *GormRepository) GetHost(ctx context.Context, id uint) (Host, error) {
	var item Host
	err := r.db.WithContext(ctx).First(&item, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Host{}, ErrHostNotFound
	}
	if err != nil {
		return Host{}, fmt.Errorf("get host: %w", err)
	}
	return item, nil
}

// ScopeHostEnvironments converts the authorization scope into SQL. An empty
// scope is deliberately represented by a false predicate, never by no WHERE.
func ScopeHostEnvironments(environments []string) func(*gorm.DB) *gorm.DB {
	values := make([]string, 0, len(environments))
	seen := make(map[string]struct{}, len(environments))
	allowAll := false
	for _, environment := range environments {
		environment = strings.ToLower(strings.TrimSpace(environment))
		if environment == "*" {
			allowAll = true
			break
		}
		if environment == "" {
			continue
		}
		if _, exists := seen[environment]; exists {
			continue
		}
		seen[environment] = struct{}{}
		values = append(values, environment)
	}
	return func(db *gorm.DB) *gorm.DB {
		if allowAll {
			return db
		}
		if len(values) == 0 {
			return db.Where("1 = 0")
		}
		return db.Where("environment IN ?", values)
	}
}

func ScopeHostKeyword(keyword string) func(*gorm.DB) *gorm.DB {
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	like := "%" + keyword + "%"
	return func(db *gorm.DB) *gorm.DB {
		if keyword == "" {
			return db
		}
		return db.Where(
			"LOWER(hostname) LIKE ? OR LOWER(private_ip) LIKE ? OR LOWER(external_id) LIKE ?",
			like, like, like,
		)
	}
}

func ScopeHostStatus(status string) func(*gorm.DB) *gorm.DB {
	status = strings.ToLower(strings.TrimSpace(status))
	return func(db *gorm.DB) *gorm.DB {
		if status == "" {
			return db
		}
		return db.Where("status = ?", status)
	}
}

func ScopeHostPage(page, pageSize int) func(*gorm.DB) *gorm.DB {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return func(db *gorm.DB) *gorm.DB {
		return db.Offset((page - 1) * pageSize).Limit(pageSize)
	}
}

func (r *GormRepository) ListHosts(ctx context.Context, filter HostFilter) ([]Host, int64, error) {
	filters := []func(*gorm.DB) *gorm.DB{
		ScopeHostEnvironments(filter.Environments),
		ScopeHostKeyword(filter.Keyword),
		ScopeHostStatus(filter.Status),
	}
	base := r.db.WithContext(ctx).Model(&Host{})
	var total int64
	if err := base.Scopes(filters...).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count hosts: %w", err)
	}
	var items []Host
	err := base.Scopes(filters...).
		Scopes(ScopeHostPage(filter.Page, filter.PageSize)).
		Order("id DESC").
		Find(&items).
		Error
	if err != nil {
		return nil, 0, fmt.Errorf("list hosts: %w", err)
	}
	return items, total, nil
}

func (r *GormRepository) UpdateHost(ctx context.Context, old Host, version uint, fields map[string]any, changes []AssetChange) (Host, error) {
	returnItem := old
	updates := make(map[string]any, len(fields)+1)
	for name, value := range fields {
		updates[name] = value
	}
	updates["version"] = gorm.Expr("version + 1")
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&Host{}).Where("id = ? AND version = ?", old.ID, version).Updates(updates)
		if result.Error != nil {
			if errors.Is(result.Error, gorm.ErrDuplicatedKey) {
				return ErrHostAlreadyExists
			}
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
	if err != nil && !errors.Is(err, ErrHostConflict) && !errors.Is(err, ErrHostAlreadyExists) {
		return Host{}, fmt.Errorf("update host: %w", err)
	}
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
