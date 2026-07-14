package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Filter struct {
	ActorID      uint
	ResourceType string
	Action       string
	Start, End   time.Time
	Page, Size   int
}

type EventWriter interface {
	InsertEvent(context.Context, Event) error
}

type EventReader interface {
	List(context.Context, Filter) ([]Event, int64, error)
}

type OutboxStore interface {
	Enqueue(context.Context, Event) error
	Pending(context.Context, int) ([]Outbox, error)
	MarkPublished(context.Context, uint) error
	MarkFailed(context.Context, uint, error, time.Time) error
}

type RecorderRepository interface {
	EventWriter
	OutboxStore
}

type GormRepository struct{ db *gorm.DB }

var _ RecorderRepository = (*GormRepository)(nil)
var _ EventReader = (*GormRepository)(nil)

func NewGormRepository(db *gorm.DB) *GormRepository { return &GormRepository{db: db} }

func (r *GormRepository) InsertEvent(ctx context.Context, event Event) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "event_id"}}, DoNothing: true}).Create(&event).Error
}
func (r *GormRepository) Enqueue(ctx context.Context, event Event) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	item := Outbox{EventID: event.EventID, Payload: json.RawMessage(payload), NextRetryAt: now, CreatedAt: now}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "event_id"}}, DoNothing: true}).Create(&item).Error
}
func (r *GormRepository) Pending(ctx context.Context, limit int) ([]Outbox, error) {
	var items []Outbox
	err := r.db.WithContext(ctx).Where("published_at IS NULL AND next_retry_at <= ?", time.Now().UTC()).Order("id ASC").Limit(limit).Find(&items).Error
	return items, err
}
func (r *GormRepository) MarkPublished(ctx context.Context, id uint) error {
	now := time.Now().UTC()
	return r.db.WithContext(ctx).Model(&Outbox{}).Where("id = ?", id).Updates(map[string]any{"published_at": now, "last_error": ""}).Error
}
func (r *GormRepository) MarkFailed(ctx context.Context, id uint, cause error, next time.Time) error {
	return r.db.WithContext(ctx).Model(&Outbox{}).Where("id = ?", id).Updates(map[string]any{
		"attempts":      gorm.Expr("attempts + 1"),
		"last_error":    truncateUTF8(cause.Error(), 512),
		"next_retry_at": next,
	}).Error
}
func (r *GormRepository) List(ctx context.Context, filter Filter) ([]Event, int64, error) {
	db := r.db.WithContext(ctx).Model(&Event{})
	if filter.ActorID > 0 {
		db = db.Where("actor_id = ?", filter.ActorID)
	}
	if filter.ResourceType != "" {
		db = db.Where("resource_type = ?", filter.ResourceType)
	}
	if filter.Action != "" {
		db = db.Where("action = ?", filter.Action)
	}
	if !filter.Start.IsZero() {
		db = db.Where("occurred_at >= ?", filter.Start)
	}
	if !filter.End.IsZero() {
		db = db.Where("occurred_at <= ?", filter.End)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []Event
	// occurred_at 可能相同，追加主键倒序保证分页顺序稳定。
	err := db.Order("occurred_at DESC, id DESC").Offset((filter.Page - 1) * filter.Size).Limit(filter.Size).Find(&items).Error
	return items, total, err
}
func DecodeOutbox(item Outbox) (Event, error) {
	var event Event
	if err := json.Unmarshal(item.Payload, &event); err != nil {
		return Event{}, fmt.Errorf("decode audit outbox: %w", err)
	}
	return event, nil
}
