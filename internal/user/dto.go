package user

import "time"

type CreateUserRequest struct {
	// 字段由 Gin 从创建用户的 JSON Body 绑定；binding tag 只负责入口格式校验。
	Username    string `json:"username" binding:"required,min=3,max=64"`
	Password    string `json:"password" binding:"required,min=6,max=72"`
	DisplayName string `json:"display_name" binding:"required,min=1,max=64"`
	Email       string `json:"email" binding:"omitempty,email,max=128"`
	Phone       string `json:"phone" binding:"omitempty,max=32"`
}

type UpdateUserRequest struct {
	// 指针区分“客户端没提交字段”和“客户端明确提交空字符串”。
	DisplayName *string `json:"display_name" binding:"omitempty,min=1,max=64"`
	Email       *string `json:"email" binding:"omitempty,email,max=128"`
	Phone       *string `json:"phone" binding:"omitempty,max=32"`
}

type ChangeUserStatusRequest struct {
	Status string `json:"status" binding:"required,oneof=active disabled locked"`
}

type ListUsersQuery struct {
	Keyword  string
	Status   string
	Page     int
	PageSize int
}

type UserResponse struct {
	ID          uint      `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Email       string    `json:"email"`
	Phone       string    `json:"phone"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type ListUsersResponse struct {
	Items    []UserResponse `json:"items"`
	Total    int64          `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
}
