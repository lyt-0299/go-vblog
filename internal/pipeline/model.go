package pipeline

import (
	"context"
	"encoding/json"
	"time"
)

const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"

	KindNodeSnapshot = "node.snapshot"
)

// Job 是 go-pipeline HTTP 合同的 DTO，不是 Vblog 的 GORM Model。
type Job struct {
	ID          uint            `json:"id"`
	Kind        string          `json:"kind"`
	NodeID      uint            `json:"node_id"`
	Environment string          `json:"environment"`
	Status      string          `json:"status"`
	Attempt     int             `json:"attempt"`
	CreatedBy   uint            `json:"created_by"`
	RequestID   string          `json:"request_id"`
	Result      json.RawMessage `json:"result,omitempty"`
	ErrorCode   string          `json:"error_code,omitempty"`
	Error       string          `json:"error,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	StartedAt   *time.Time      `json:"started_at,omitempty"`
	FinishedAt  *time.Time      `json:"finished_at,omitempty"`
}

type JobPage struct {
	Items    []Job `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

type SubmitJobInput struct {
	Kind   string `json:"kind" binding:"required,max=64"`
	NodeID uint   `json:"node_id" binding:"required"`
}

type ListJobsQuery struct {
	Status   string
	Page     int
	PageSize int
}

// Identity 只接受 Vblog 已认证 Context 中的用户编号和本次请求编号。
type Identity struct {
	UserID    uint
	RequestID string
}

type JobClient interface {
	SubmitJob(context.Context, Identity, SubmitJobInput) (Job, error)
	GetJob(context.Context, Identity, uint) (Job, error)
	ListJobs(context.Context, Identity, ListJobsQuery) (JobPage, error)
}
