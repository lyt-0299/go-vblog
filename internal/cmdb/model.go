package cmdb

import "time"

const (
	HostStatusActive   = "active"
	HostStatusRetiring = "retiring"
	HostStatusRetired  = "retired"
)

type Host struct {
	ID          uint       `gorm:"primaryKey"`
	Provider    string     `gorm:"size:32;not null;default:'manual';uniqueIndex:uk_cmdb_hosts_external"`
	Account     string     `gorm:"size:64;not null;default:'';uniqueIndex:uk_cmdb_hosts_external"`
	Region      string     `gorm:"size:64;not null;default:'';uniqueIndex:uk_cmdb_hosts_external"`
	ExternalID  string     `gorm:"size:128;not null;default:'';uniqueIndex:uk_cmdb_hosts_external"`
	Hostname    string     `gorm:"size:128;not null;index:idx_cmdb_hosts_hostname"`
	PrivateIP   string     `gorm:"size:64;not null;default:'';index:idx_cmdb_hosts_private_ip"`
	PublicIP    string     `gorm:"size:64;not null;default:''"`
	OS          string     `gorm:"size:128;not null;default:''"`
	Environment string     `gorm:"size:32;not null;default:'unassigned';index:idx_cmdb_hosts_filter,priority:1"`
	OwnerID     uint       `gorm:"not null;default:0;index:idx_cmdb_hosts_filter,priority:3"`
	Status      string     `gorm:"size:32;not null;default:'active';index:idx_cmdb_hosts_filter,priority:2"`
	Version     uint       `gorm:"not null;default:1"`
	LastSeenAt  *time.Time `gorm:"index:idx_cmdb_hosts_last_seen_at"`
	CreatedAt   time.Time  `gorm:"not null"`
	UpdatedAt   time.Time  `gorm:"not null"`
}

func (Host) TableName() string { return "cmdb_hosts" }

type AssetChange struct {
	ID         uint      `gorm:"primaryKey"`
	AssetType  string    `gorm:"size:32;not null;index:idx_cmdb_asset_changes_asset,priority:1"`
	AssetID    uint      `gorm:"not null;index:idx_cmdb_asset_changes_asset,priority:2"`
	Field      string    `gorm:"size:64;not null"`
	OldValue   string    `gorm:"type:text;not null"`
	NewValue   string    `gorm:"type:text;not null"`
	OperatorID uint      `gorm:"not null;index:idx_cmdb_asset_changes_operator,priority:1"`
	RequestID  string    `gorm:"size:64;not null;index:idx_cmdb_asset_changes_request_id"`
	ChangedAt  time.Time `gorm:"not null;index:idx_cmdb_asset_changes_asset,priority:3;index:idx_cmdb_asset_changes_operator,priority:2"`
}

func (AssetChange) TableName() string { return "cmdb_asset_changes" }

type SyncRun struct {
	ID         uint      `gorm:"primaryKey"`
	Provider   string    `gorm:"size:32;not null;index:idx_cmdb_sync_runs_source,priority:1"`
	Account    string    `gorm:"size:64;not null;index:idx_cmdb_sync_runs_source,priority:2"`
	Region     string    `gorm:"size:64;not null;index:idx_cmdb_sync_runs_source,priority:3"`
	Status     string    `gorm:"size:32;not null;index:idx_cmdb_sync_runs_status"`
	Pages      int       `gorm:"not null;default:0"`
	Discovered int       `gorm:"not null;default:0"`
	Created    int       `gorm:"not null;default:0"`
	Updated    int       `gorm:"not null;default:0"`
	Failed     int       `gorm:"not null;default:0"`
	Error      string    `gorm:"size:512;not null;default:''"`
	StartedAt  time.Time `gorm:"not null;index:idx_cmdb_sync_runs_started_at"`
	FinishedAt *time.Time
}

func (SyncRun) TableName() string { return "cmdb_sync_runs" }

type Credential struct {
	ID          uint      `gorm:"primaryKey"`
	Name        string    `gorm:"size:64;not null;uniqueIndex:uk_cmdb_credentials_name"`
	Provider    string    `gorm:"size:32;not null;index:idx_cmdb_credentials_provider"`
	Ciphertext  []byte    `gorm:"type:blob;not null" json:"-"`
	Nonce       []byte    `gorm:"type:varbinary(32);not null" json:"-"`
	KeyVersion  string    `gorm:"size:32;not null"`
	Fingerprint string    `gorm:"size:64;not null;index:idx_cmdb_credentials_fingerprint"`
	CreatedAt   time.Time `gorm:"not null"`
	UpdatedAt   time.Time `gorm:"not null"`
}

func (Credential) TableName() string { return "cmdb_credentials" }
