package audit

import "time"

type Event struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	EventID      string    `gorm:"size:64;not null;uniqueIndex" json:"event_id"`
	ActorType    string    `gorm:"size:32;not null;index" json:"actor_type"`
	ActorID      uint      `gorm:"not null;index:idx_actor_time" json:"actor_id"`
	ActorName    string    `gorm:"size:64;not null;default:''" json:"actor_name"`
	ResourceType string    `gorm:"size:64;not null;index:idx_resource_time" json:"resource_type"`
	ResourceID   string    `gorm:"size:128;not null;default:'';index:idx_resource_time" json:"resource_id"`
	Action       string    `gorm:"size:128;not null;index" json:"action"`
	Method       string    `gorm:"size:16;not null;default:''" json:"method"`
	Path         string    `gorm:"size:255;not null;default:''" json:"path"`
	RequestID    string    `gorm:"size:64;not null;index" json:"request_id"`
	IP           string    `gorm:"size:64;not null;default:''" json:"ip"`
	Success      bool      `gorm:"not null;index" json:"success"`
	StatusCode   int       `gorm:"not null;default:0" json:"status_code"`
	Failure      string    `gorm:"size:512;not null;default:''" json:"failure"`
	Payload      []byte    `gorm:"type:json;not null" json:"payload"`
	OccurredAt   time.Time `gorm:"not null;index:idx_actor_time;index:idx_resource_time" json:"occurred_at"`
}

type Outbox struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	EventID     string     `gorm:"size:64;not null;uniqueIndex" json:"event_id"`
	Payload     []byte     `gorm:"type:json;not null" json:"payload"`
	Attempts    int        `gorm:"not null;default:0" json:"attempts"`
	LastError   string     `gorm:"size:512;not null;default:''" json:"last_error"`
	NextRetryAt time.Time  `gorm:"not null;index" json:"next_retry_at"`
	PublishedAt *time.Time `json:"published_at,omitempty"`
	CreatedAt   time.Time  `gorm:"not null" json:"created_at"`
}
