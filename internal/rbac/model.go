package rbac

import "time"

type Role struct {
	ID          uint         `gorm:"primaryKey" json:"id"`
	Code        string       `gorm:"size:64;not null;uniqueIndex" json:"code"`
	Name        string       `gorm:"size:64;not null" json:"name"`
	Description string       `gorm:"size:255;not null;default:''" json:"description"`
	Permissions []Permission `gorm:"many2many:role_permissions" json:"permissions,omitempty"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

type Permission struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Code        string    `gorm:"size:128;not null;uniqueIndex" json:"code"`
	Name        string    `gorm:"size:128;not null" json:"name"`
	Type        string    `gorm:"size:16;not null;default:'api';index" json:"type"`
	Description string    `gorm:"size:255;not null;default:''" json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type UserRole struct {
	UserID    uint      `gorm:"primaryKey" json:"user_id"`
	RoleID    uint      `gorm:"primaryKey" json:"role_id"`
	CreatedAt time.Time `json:"created_at"`
}

type RolePermission struct {
	RoleID       uint      `gorm:"primaryKey" json:"role_id"`
	PermissionID uint      `gorm:"primaryKey" json:"permission_id"`
	CreatedAt    time.Time `json:"created_at"`
}

// RoleScope 表示角色对某类资源可见的值，例如 environment=prod。
// Value 为 "*" 时表示该资源的全部范围；空集合始终表示没有数据范围。
type RoleScope struct {
	RoleID    uint      `gorm:"primaryKey" json:"role_id"`
	Resource  string    `gorm:"size:64;primaryKey" json:"resource"`
	Value     string    `gorm:"size:128;primaryKey" json:"value"`
	CreatedAt time.Time `json:"created_at"`
}
