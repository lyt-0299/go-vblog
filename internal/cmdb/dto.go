package cmdb

import "time"

type CreateHostRequest struct {
	Hostname    string `json:"hostname" binding:"required,max=128"`
	PrivateIP   string `json:"private_ip" binding:"max=64"`
	PublicIP    string `json:"public_ip" binding:"max=64"`
	OS          string `json:"os" binding:"max=128"`
	Environment string `json:"environment" binding:"required,max=32"`
	OwnerID     uint   `json:"owner_id"`
}

type UpdateHostRequest struct {
	Hostname  *string `json:"hostname" binding:"omitempty,max=128"`
	PrivateIP *string `json:"private_ip" binding:"omitempty,max=64"`
	PublicIP  *string `json:"public_ip" binding:"omitempty,max=64"`
	OS        *string `json:"os" binding:"omitempty,max=128"`
	OwnerID   *uint   `json:"owner_id"`
	Status    *string `json:"status" binding:"omitempty,max=32"`
	Version   uint    `json:"version" binding:"required,gte=1"`
}

// HostResponse is the stable HTTP representation. Database-only changes to Host
// do not become API fields until they are deliberately mapped here.
type HostResponse struct {
	ID          uint       `json:"id"`
	Provider    string     `json:"provider"`
	Account     string     `json:"account"`
	Region      string     `json:"region"`
	ExternalID  string     `json:"external_id"`
	Hostname    string     `json:"hostname"`
	PrivateIP   string     `json:"private_ip"`
	PublicIP    string     `json:"public_ip"`
	OS          string     `json:"os"`
	Environment string     `json:"environment"`
	OwnerID     uint       `json:"owner_id"`
	Status      string     `json:"status"`
	Version     uint       `json:"version"`
	LastSeenAt  *time.Time `json:"last_seen_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type Page[T any] struct {
	Items    []T   `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

func (h Host) ToResponse() HostResponse {
	// 显式映射是 HTTP 暴露白名单。数据库模型以后增加内部同步字段时，
	// 不会因为两个 struct 恰好同构而自动进入响应。
	return HostResponse{
		ID: h.ID, Provider: h.Provider, Account: h.Account, Region: h.Region,
		ExternalID: h.ExternalID, Hostname: h.Hostname,
		PrivateIP: h.PrivateIP, PublicIP: h.PublicIP, OS: h.OS,
		Environment: h.Environment, OwnerID: h.OwnerID, Status: h.Status,
		Version: h.Version, LastSeenAt: h.LastSeenAt,
		CreatedAt: h.CreatedAt, UpdatedAt: h.UpdatedAt,
	}
}
