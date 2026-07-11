package job

import (
	"fmt"
	"time"
)

const (
	StatusPending  = "pending"
	StatusRunning  = "running"
	StatusSuccess  = "success"
	StatusFailed   = "failed"
	StatusCanceled = "canceled"
	StatusTimeout  = "timeout"
)

type Definition struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	Code           string    `gorm:"size:64;not null;uniqueIndex" json:"code"`
	Name           string    `gorm:"size:128;not null" json:"name"`
	Executor       string    `gorm:"size:64;not null" json:"executor"`
	TimeoutSeconds int       `gorm:"not null;default:300" json:"timeout_seconds"`
	MaxRetry       int       `gorm:"not null;default:0" json:"max_retry"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Run struct {
	ID              uint       `gorm:"primaryKey" json:"id"`
	JobID           uint       `gorm:"not null;index" json:"job_id"`
	OperatorID      uint       `gorm:"not null;index" json:"operator_id"`
	IdempotencyKey  string     `gorm:"size:128;not null;uniqueIndex" json:"idempotency_key"`
	Status          string     `gorm:"size:32;not null;index" json:"status"`
	Params          []byte     `gorm:"type:json;not null" json:"params"`
	Result          []byte     `gorm:"type:json;not null" json:"result"`
	Error           string     `gorm:"size:1024;not null;default:''" json:"error"`
	Attempt         int        `gorm:"not null;default:0" json:"attempt"`
	OwnerID         string     `gorm:"size:64;not null;default:'';index" json:"owner_id"`
	FencingToken    uint64     `gorm:"not null;default:0" json:"fencing_token"`
	LeaseUntil      *time.Time `json:"lease_until,omitempty"`
	CancelRequested bool       `gorm:"not null;default:false" json:"cancel_requested"`
	StartedAt       *time.Time `json:"started_at,omitempty"`
	FinishedAt      *time.Time `json:"finished_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	Executor        string     `gorm:"-" json:"executor,omitempty"`
	TimeoutSeconds  int        `gorm:"-" json:"-"`
}

type Log struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	RunID     uint      `gorm:"not null;uniqueIndex:uk_run_seq" json:"run_id"`
	Seq       uint64    `gorm:"not null;uniqueIndex:uk_run_seq" json:"seq"`
	Level     string    `gorm:"size:16;not null" json:"level"`
	Message   string    `gorm:"type:text;not null" json:"message"`
	CreatedAt time.Time `gorm:"not null;index" json:"created_at"`
}

var transitions = map[string]map[string]struct{}{
	StatusPending: {StatusRunning: {}, StatusCanceled: {}},
	StatusRunning: {StatusSuccess: {}, StatusFailed: {}, StatusCanceled: {}, StatusTimeout: {}},
	StatusFailed:  {StatusPending: {}},
}

func ValidateTransition(from, to string) error {
	if _, ok := transitions[from][to]; !ok {
		return fmt.Errorf("invalid job transition %s -> %s", from, to)
	}
	return nil
}
