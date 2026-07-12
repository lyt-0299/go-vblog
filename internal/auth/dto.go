package auth

import (
	"time"

	"vblog-stage1-book-api/internal/user"
)

type LoginRequest struct {
	// Username/Password 由 Gin 从登录 JSON Body 绑定，Service 再做业务校验。
	Username string `json:"username" binding:"required,min=3,max=64"`
	Password string `json:"password" binding:"required,min=6,max=72"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type TokenResponse struct {
	AccessToken      string            `json:"access_token"`
	RefreshToken     string            `json:"refresh_token"`
	TokenType        string            `json:"token_type"`
	ExpiresAt        time.Time         `json:"expires_at"`
	RefreshExpiresAt time.Time         `json:"refresh_expires_at"`
	User             user.UserResponse `json:"user"`
}

type Identity struct {
	// User 是安全的 user.UserResponse；AccessToken 只在当前请求上下文内供登出使用。
	User        user.UserResponse
	AccessToken string
}
