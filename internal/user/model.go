package user

import (
	"time"

	"gorm.io/gorm"
)

const (
	UserStatusActive   = "active"
	UserStatusDisabled = "disabled"
	UserStatusLocked   = "locked"
)

type User struct {
	// ID 与时间字段由 GORM/数据库维护；Handler 不直接用这个 Model 接收请求。
	ID       uint   `gorm:"primaryKey" json:"id"`
	Username string `gorm:"size:64;not null;uniqueIndex" json:"username"`
	// PasswordHash 来自 password.Hash；json:"-" 防止响应泄露密码摘要。
	PasswordHash string         `gorm:"size:255;not null" json:"-"`
	DisplayName  string         `gorm:"size:64;not null" json:"display_name"`
	Email        string         `gorm:"size:128;not null;default:''" json:"email"`
	Phone        string         `gorm:"size:32;not null;default:''" json:"phone"`
	Status       string         `gorm:"size:32;not null;default:'active';index" json:"status"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}

func (u User) ToResponse() UserResponse {
	// 只复制允许返回给客户端的字段，PasswordHash 和 DeletedAt 留在 Model 内部。
	return UserResponse{
		ID:          u.ID,
		Username:    u.Username,
		DisplayName: u.DisplayName,
		Email:       u.Email,
		Phone:       u.Phone,
		Status:      u.Status,
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
}
