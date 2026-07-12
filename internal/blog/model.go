package blog

import (
	"time"

	"gorm.io/gorm"

	"vblog-stage1-book-api/internal/user"
)

const (
	StatusDraft     = "draft"
	StatusPublished = "published"
	StatusArchived  = "archived"
)

type Blog struct {
	ID         uint           `gorm:"primaryKey" json:"id"`
	Title      string         `gorm:"size:128;not null;index" json:"title"`
	Content    string         `gorm:"type:text;not null" json:"content"`
	Summary    string         `gorm:"size:512;not null;default:''" json:"summary"`
	Status     string         `gorm:"size:32;not null;default:'draft';index" json:"status"`
	AuthorID   uint           `gorm:"not null;index" json:"author_id"`
	Author     user.User      `gorm:"foreignKey:AuthorID" json:"-"`
	CategoryID *uint          `gorm:"index" json:"category_id,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
	DeletedAt  gorm.DeletedAt `gorm:"index" json:"-"`
}

func (Blog) TableName() string {
	return "blogs"
}

func (b Blog) ToResponse() BlogResponse {
	// b.Author 由 Repository Preload；响应只带展示名，不暴露完整 User Model。
	return BlogResponse{
		ID:         b.ID,
		Title:      b.Title,
		Content:    b.Content,
		Summary:    b.Summary,
		Status:     b.Status,
		AuthorID:   b.AuthorID,
		AuthorName: b.Author.DisplayName,
		CategoryID: b.CategoryID,
		CreatedAt:  b.CreatedAt,
		UpdatedAt:  b.UpdatedAt,
	}
}
