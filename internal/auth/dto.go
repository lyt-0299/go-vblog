package auth

import (
	"time"

	"vblog-stage1-book-api/internal/user"
)

type LoginRequest struct {
	Username string `json:"username" binding:"required,min=3,max=64"`
	Password string `json:"password" binding:"required,min=6,max=72"`
	// ClientIP is filled by the HTTP Handler after trusted-proxy processing; it is never accepted from JSON.
	ClientIP string `json:"-"`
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
	User        user.UserResponse
	AccessToken string
}
