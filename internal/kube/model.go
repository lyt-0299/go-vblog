package kube

import "time"

type Cluster struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	Name          string    `gorm:"size:64;not null;uniqueIndex" json:"name"`
	Environment   string    `gorm:"size:32;not null;index" json:"environment"`
	APIServer     string    `gorm:"size:255;not null" json:"api_server"`
	CredentialRef string    `gorm:"size:128;not null" json:"credential_ref"`
	Status        string    `gorm:"size:32;not null;default:'active';index" json:"status"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}
type PodResponse struct {
	Name      string            `json:"name"`
	Namespace string            `json:"namespace"`
	UID       string            `json:"uid"`
	Node      string            `json:"node"`
	Phase     string            `json:"phase"`
	Ready     bool              `json:"ready"`
	Restarts  int32             `json:"restarts"`
	Images    []string          `json:"images"`
	Labels    map[string]string `json:"labels"`
	CreatedAt time.Time         `json:"created_at"`
}
type PodPage struct {
	Items           []PodResponse `json:"items"`
	Continue        string        `json:"continue"`
	ResourceVersion string        `json:"resource_version"`
}
