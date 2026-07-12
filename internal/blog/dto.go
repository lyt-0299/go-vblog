package blog

import "time"

type CreateBlogRequest struct {
	// 字段来自创建文章 JSON；CategoryID 用指针区分未提交与明确选择分类。
	Title      string `json:"title" binding:"required,min=1,max=128"`
	Content    string `json:"content" binding:"required,min=1"`
	Summary    string `json:"summary" binding:"omitempty,max=512"`
	Status     string `json:"status" binding:"omitempty,oneof=draft published archived"`
	CategoryID *uint  `json:"category_id" binding:"omitempty,gte=1"`
}

type UpdateBlogRequest struct {
	Title      string `json:"title" binding:"required,min=1,max=128"`
	Content    string `json:"content" binding:"required,min=1"`
	Summary    string `json:"summary" binding:"omitempty,max=512"`
	Status     string `json:"status" binding:"required,oneof=draft published archived"`
	CategoryID *uint  `json:"category_id" binding:"omitempty,gte=1"`
}

type PatchBlogRequest struct {
	// PATCH 全部使用指针，Service 才能只更新客户端明确提交的字段，包括空字符串。
	Title      *string `json:"title" binding:"omitempty,max=128"`
	Content    *string `json:"content" binding:"omitempty"`
	Summary    *string `json:"summary" binding:"omitempty,max=512"`
	Status     *string `json:"status" binding:"omitempty,oneof=draft published archived"`
	CategoryID *uint   `json:"category_id" binding:"omitempty,gte=1"`
}

type QueryBlogRequest struct {
	Keyword    string `form:"keyword" binding:"omitempty,max=128"`
	Status     string `form:"status"`
	AuthorID   uint   `form:"author_id" binding:"omitempty,gte=1"`
	CategoryID uint   `form:"category_id" binding:"omitempty,gte=1"`
	Page       int    `form:"page" binding:"omitempty,gte=1"`
	PageSize   int    `form:"page_size" binding:"omitempty,gte=1"`
}

type BlogResponse struct {
	ID         uint      `json:"id"`
	Title      string    `json:"title"`
	Content    string    `json:"content"`
	Summary    string    `json:"summary"`
	Status     string    `json:"status"`
	AuthorID   uint      `json:"author_id"`
	AuthorName string    `json:"author_name,omitempty"`
	CategoryID *uint     `json:"category_id,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type ListBlogsResponse struct {
	Items    []BlogResponse `json:"items"`
	Total    int64          `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
}
