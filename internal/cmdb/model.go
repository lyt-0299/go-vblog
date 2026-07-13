package cmdb

import "time"

const (
	HostStatusActive   = "active"
	HostStatusRetiring = "retiring"
	HostStatusRetired  = "retired"
)

type Host struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	Provider    string     `gorm:"size:32;not null;default:'manual';uniqueIndex:uk_host_external" json:"provider"`
	Account     string     `gorm:"size:64;not null;default:'';uniqueIndex:uk_host_external" json:"account"`
	Region      string     `gorm:"size:64;not null;default:'';uniqueIndex:uk_host_external" json:"region"`
	ExternalID  string     `gorm:"size:128;not null;default:'';uniqueIndex:uk_host_external" json:"external_id"`
	Hostname    string     `gorm:"size:128;not null;index" json:"hostname"`
	PrivateIP   string     `gorm:"size:64;not null;default:'';index" json:"private_ip"`
	PublicIP    string     `gorm:"size:64;not null;default:''" json:"public_ip"`
	OS          string     `gorm:"size:128;not null;default:''" json:"os"`
	Environment string     `gorm:"size:32;not null;default:'unassigned';index" json:"environment"`
	OwnerID     uint       `gorm:"not null;default:0;index" json:"owner_id"`
	Status      string     `gorm:"size:32;not null;default:'active';index" json:"status"`
	Version     uint       `gorm:"not null;default:1" json:"version"`
	LastSeenAt  *time.Time `json:"last_seen_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type AssetChange struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	AssetType  string    `gorm:"size:32;not null;index:idx_asset_change" json:"asset_type"`
	AssetID    uint      `gorm:"not null;index:idx_asset_change" json:"asset_id"`
	Field      string    `gorm:"size:64;not null" json:"field"`
	OldValue   string    `gorm:"type:text;not null" json:"old_value"`
	NewValue   string    `gorm:"type:text;not null" json:"new_value"`
	OperatorID uint      `gorm:"not null;index" json:"operator_id"`
	RequestID  string    `gorm:"size:64;not null;index" json:"request_id"`
	ChangedAt  time.Time `gorm:"not null;index" json:"changed_at"`
}

type SyncRun struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	Provider   string     `gorm:"size:32;not null;index" json:"provider"`
	Account    string     `gorm:"size:64;not null;index" json:"account"`
	Region     string     `gorm:"size:64;not null" json:"region"`
	Status     string     `gorm:"size:32;not null;index" json:"status"`
	Pages      int        `gorm:"not null;default:0" json:"pages"`
	Discovered int        `gorm:"not null;default:0" json:"discovered"`
	Created    int        `gorm:"not null;default:0" json:"created"`
	Updated    int        `gorm:"not null;default:0" json:"updated"`
	Failed     int        `gorm:"not null;default:0" json:"failed"`
	Error      string     `gorm:"size:512;not null;default:''" json:"error"`
	StartedAt  time.Time  `gorm:"not null" json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

type Credential struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Name        string    `gorm:"size:64;not null;uniqueIndex" json:"name"`
	Provider    string    `gorm:"size:32;not null;index" json:"provider"`
	Ciphertext  []byte    `gorm:"type:blob;not null" json:"-"`
	Nonce       []byte    `gorm:"type:varbinary(32);not null" json:"-"`
	KeyVersion  string    `gorm:"size:32;not null" json:"key_version"`
	Fingerprint string    `gorm:"size:64;not null;index" json:"fingerprint"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
