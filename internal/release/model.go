package release

import (
	"fmt"
	"time"
)

const (
	StatusPendingApproval = "pending_approval"
	StatusApproved        = "approved"
	StatusDeploying       = "deploying"
	StatusSuccess         = "success"
	StatusFailed          = "failed"
	StatusRejected        = "rejected"
	StatusRollingBack     = "rolling_back"
	StatusRolledBack      = "rolled_back"
)

type Release struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	ApplicationID uint      `gorm:"not null;index" json:"application_id"`
	Environment   string    `gorm:"size:32;not null;index:idx_active_release" json:"environment"`
	ClusterID     uint      `gorm:"not null" json:"cluster_id"`
	Namespace     string    `gorm:"size:128;not null" json:"namespace"`
	Deployment    string    `gorm:"size:128;not null" json:"deployment"`
	Container     string    `gorm:"size:128;not null" json:"container"`
	GitCommit     string    `gorm:"size:64;not null" json:"git_commit"`
	Image         string    `gorm:"size:255;not null" json:"image"`
	ImageDigest   string    `gorm:"size:128;not null" json:"image_digest"`
	PreviousImage string    `gorm:"size:255;not null;default:''" json:"previous_image"`
	ApplicantID   uint      `gorm:"not null;index" json:"applicant_id"`
	Status        string    `gorm:"size:32;not null;index:idx_active_release" json:"status"`
	JobRunID      uint      `gorm:"not null;default:0;index" json:"job_run_id"`
	Failure       string    `gorm:"size:1024;not null;default:''" json:"failure"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}
type Approval struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	ReleaseID  uint      `gorm:"not null;index" json:"release_id"`
	ApproverID uint      `gorm:"not null;index" json:"approver_id"`
	Decision   string    `gorm:"size:32;not null" json:"decision"`
	Comment    string    `gorm:"size:512;not null;default:''" json:"comment"`
	CreatedAt  time.Time `json:"created_at"`
}
type DeploymentRecord struct {
	ID              uint      `gorm:"primaryKey" json:"id"`
	ReleaseID       uint      `gorm:"not null;index" json:"release_id"`
	ClusterID       uint      `gorm:"not null" json:"cluster_id"`
	Namespace       string    `gorm:"size:128;not null" json:"namespace"`
	Deployment      string    `gorm:"size:128;not null" json:"deployment"`
	Container       string    `gorm:"size:128;not null" json:"container"`
	OldImage        string    `gorm:"size:255;not null;default:''" json:"old_image"`
	NewImage        string    `gorm:"size:255;not null" json:"new_image"`
	ResourceVersion string    `gorm:"size:64;not null;default:''" json:"resource_version"`
	CreatedAt       time.Time `json:"created_at"`
}

var transitions = map[string]map[string]struct{}{
	StatusPendingApproval: {StatusApproved: {}, StatusRejected: {}},
	StatusApproved:        {StatusDeploying: {}},
	StatusDeploying:       {StatusSuccess: {}, StatusFailed: {}, StatusRollingBack: {}},
	StatusFailed:          {StatusDeploying: {}, StatusRollingBack: {}},
	StatusSuccess:         {StatusRollingBack: {}},
	StatusRollingBack:     {StatusRolledBack: {}, StatusFailed: {}},
}

func ValidateTransition(from, to string) error {
	if _, ok := transitions[from][to]; !ok {
		return fmt.Errorf("invalid release transition %s -> %s", from, to)
	}
	return nil
}
