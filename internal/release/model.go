package release

import (
	"fmt"
	"time"

	"vblog-stage1-book-api/internal/pipeline"
)

const (
	StatusPendingApproval = "pending_approval"
	StatusApproved        = "approved"
	StatusSubmitted       = "submitted"
	StatusRejected        = "rejected"
)

type Release struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	ApplicationID uint      `gorm:"not null;index" json:"application_id"`
	Environment   string    `gorm:"size:32;not null;index" json:"environment"`
	Namespace     string    `gorm:"size:63;not null" json:"namespace"`
	Deployment    string    `gorm:"size:253;not null" json:"deployment"`
	Container     string    `gorm:"size:63;not null" json:"container"`
	GitCommit     string    `gorm:"size:64;not null" json:"git_commit"`
	Image         string    `gorm:"size:512;not null" json:"image"`
	ApplicantID   uint      `gorm:"not null;index" json:"applicant_id"`
	Status        string    `gorm:"size:32;not null;index" json:"status"`
	PipelineRunID *uint     `gorm:"uniqueIndex" json:"pipeline_run_id,omitempty"`
	CreatedAt     time.Time `gorm:"index" json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Approval struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	ReleaseID  uint      `gorm:"not null;uniqueIndex" json:"release_id"`
	ApproverID uint      `gorm:"not null;index" json:"approver_id"`
	Decision   string    `gorm:"size:16;not null" json:"decision"`
	Comment    string    `gorm:"size:512;not null;default:''" json:"comment"`
	CreatedAt  time.Time `json:"created_at"`
}

type Detail struct {
	Release  Release       `json:"release"`
	Approval *Approval     `json:"approval,omitempty"`
	Run      *pipeline.Run `json:"run,omitempty"`
}

type Page struct {
	Items    []Release `json:"items"`
	Total    int64     `json:"total"`
	Page     int       `json:"page"`
	PageSize int       `json:"page_size"`
}

var releaseTransitions = map[string]map[string]struct{}{
	StatusPendingApproval: {StatusApproved: {}, StatusRejected: {}},
	StatusApproved:        {StatusSubmitted: {}},
}

func ValidateTransition(from string, to string) error {
	next, exists := releaseTransitions[from]
	if !exists {
		return fmt.Errorf("%w: terminal or unknown release state %q", ErrConflict, from)
	}
	if _, allowed := next[to]; !allowed {
		return fmt.Errorf("%w: invalid release transition %s -> %s", ErrConflict, from, to)
	}
	return nil
}
