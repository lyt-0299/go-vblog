package auth

import (
	"fmt"
	"time"

	"gorm.io/gorm"
)

const (
	TokenTypeAccess  = "access"
	TokenTypeRefresh = "refresh"
)

type Token struct {
	ID           uint           `gorm:"primaryKey" json:"id"`
	UserID       uint           `gorm:"not null;index" json:"user_id"`
	TokenHash    string         `gorm:"size:64;not null;uniqueIndex" json:"-"`
	TokenPreview string         `gorm:"size:16;not null" json:"token_preview"`
	Type         string         `gorm:"size:32;not null;index" json:"type"`
	SessionID    string         `gorm:"size:64;not null;index" json:"session_id"`
	FamilyID     string         `gorm:"size:64;not null;index" json:"-"`
	ParentHash   string         `gorm:"size:64;index" json:"-"`
	IssuedAt     time.Time      `gorm:"not null" json:"issued_at"`
	ExpiresAt    time.Time      `gorm:"not null;index" json:"expires_at"`
	RevokedAt    *time.Time     `gorm:"index" json:"revoked_at,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}

func (Token) TableName() string {
	return "tokens"
}

func (t Token) IsExpired(now time.Time) bool {
	return !now.Before(t.ExpiresAt)
}

func (t Token) IsRevoked() bool {
	return t.RevokedAt != nil
}

func (t Token) String() string {
	return fmt.Sprintf(
		"token(type=%s,user_id=%d,preview=%s,expires_at=%s,revoked=%t)",
		t.Type,
		t.UserID,
		t.TokenPreview,
		t.ExpiresAt.Format(time.RFC3339),
		t.IsRevoked(),
	)
}
