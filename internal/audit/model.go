package audit

import (
	"encoding/json"
	"time"
)

type Event struct {
	ID           uint            `gorm:"primaryKey" json:"id"`
	EventID      string          `gorm:"size:64;not null;uniqueIndex:uk_audit_events_event_id" json:"event_id"`
	ActorType    string          `gorm:"size:32;not null;index:idx_audit_events_actor_type" json:"actor_type"`
	ActorID      uint            `gorm:"not null;index:idx_audit_events_actor_time" json:"actor_id"`
	ActorName    string          `gorm:"size:64;not null;default:''" json:"actor_name"`
	ResourceType string          `gorm:"size:64;not null;index:idx_audit_events_resource_time" json:"resource_type"`
	ResourceID   string          `gorm:"size:128;not null;default:'';index:idx_audit_events_resource_time" json:"resource_id"`
	Action       string          `gorm:"size:128;not null;index:idx_audit_events_action" json:"action"`
	Method       string          `gorm:"size:16;not null;default:''" json:"method"`
	Path         string          `gorm:"size:255;not null;default:''" json:"path"`
	RequestID    string          `gorm:"size:64;not null;index:idx_audit_events_request_id" json:"request_id"`
	IP           string          `gorm:"size:64;not null;default:''" json:"ip"`
	Success      bool            `gorm:"not null;index:idx_audit_events_success" json:"success"`
	StatusCode   int             `gorm:"not null;default:0" json:"status_code"`
	Failure      string          `gorm:"size:512;not null;default:''" json:"failure"`
	Payload      json.RawMessage `gorm:"type:json;not null" json:"payload"`
	OccurredAt   time.Time       `gorm:"not null;index:idx_audit_events_actor_time;index:idx_audit_events_resource_time" json:"occurred_at"`
}

func (Event) TableName() string { return "audit_events" }

type Outbox struct {
	ID          uint            `gorm:"primaryKey" json:"id"`
	EventID     string          `gorm:"size:64;not null;uniqueIndex:uk_audit_outboxes_event_id" json:"event_id"`
	Payload     json.RawMessage `gorm:"type:json;not null" json:"payload"`
	Attempts    int             `gorm:"not null;default:0" json:"attempts"`
	LastError   string          `gorm:"size:512;not null;default:''" json:"last_error"`
	NextRetryAt time.Time       `gorm:"not null;index:idx_audit_outboxes_next_retry_at" json:"next_retry_at"`
	PublishedAt *time.Time      `gorm:"index:idx_audit_outboxes_published_at" json:"published_at,omitempty"`
	CreatedAt   time.Time       `gorm:"not null" json:"created_at"`
}

func (Outbox) TableName() string { return "audit_outboxes" }
