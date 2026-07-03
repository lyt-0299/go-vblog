package book

import "time"

type CreateBookRequest struct {
	Title     string `json:"title" binding:"required,min=1,max=128"`
	Author    string `json:"author" binding:"required,min=1,max=64"`
	ISBN      string `json:"isbn" binding:"required,min=6,max=32"`
	PriceCent int    `json:"price_cent" binding:"gte=0"`
	Stock     int    `json:"stock" binding:"gte=0"`
}

type UpdateBookRequest struct {
	Title     *string `json:"title" binding:"omitempty,min=1,max=128"`
	Author    *string `json:"author" binding:"omitempty,min=1,max=64"`
	PriceCent *int    `json:"price_cent" binding:"omitempty,gte=0"`
	Stock     *int    `json:"stock" binding:"omitempty,gte=0"`
}

type ListBooksQuery struct {
	Keyword  string
	Page     int
	PageSize int
}

type BookResponse struct {
	ID        uint      `json:"id"`
	Title     string    `json:"title"`
	Author    string    `json:"author"`
	ISBN      string    `json:"isbn"`
	PriceCent int       `json:"price_cent"`
	Stock     int       `json:"stock"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ListBooksResponse struct {
	Items    []BookResponse `json:"items"`
	Total    int64          `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
}
