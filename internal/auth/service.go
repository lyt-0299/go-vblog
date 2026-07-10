package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/password"
	"vblog-stage1-book-api/internal/user"
)

const (
	DefaultAccessTokenTTL  = 2 * time.Hour
	DefaultRefreshTokenTTL = 7 * 24 * time.Hour
	TokenTypeBearer        = "Bearer"
)

type Service struct {
	userProvider UserProvider
	tokenRepo    Repository
	log          *slog.Logger
	accessTTL    time.Duration
	refreshTTL   time.Duration
	now          func() time.Time
}

func NewService(userRepo user.Repository, tokenRepo Repository, log *slog.Logger) *Service {
	return newService(repositoryUserProvider{repo: userRepo}, tokenRepo, log)
}

func NewServiceWithUserService(userService *user.Service, tokenRepo Repository, log *slog.Logger) *Service {
	return newService(userService, tokenRepo, log)
}

func newService(userProvider UserProvider, tokenRepo Repository, log *slog.Logger) *Service {
	return &Service{
		userProvider: userProvider,
		tokenRepo:    tokenRepo,
		log:          log,
		accessTTL:    DefaultAccessTokenTTL,
		refreshTTL:   DefaultRefreshTokenTTL,
		now:          time.Now,
	}
}

type UserProvider interface {
	FindByUsername(context.Context, string) (user.User, error)
	FindByID(context.Context, uint) (user.User, error)
}

type repositoryUserProvider struct {
	repo user.Repository
}

func (p repositoryUserProvider) FindByUsername(ctx context.Context, username string) (user.User, error) {
	return p.repo.GetByUsername(ctx, username)
}

func (p repositoryUserProvider) FindByID(ctx context.Context, id uint) (user.User, error) {
	return p.repo.GetByID(ctx, id)
}

func (s *Service) Login(ctx context.Context, req LoginRequest) (TokenResponse, error) {
	username := strings.TrimSpace(req.Username)
	if username == "" || strings.TrimSpace(req.Password) == "" {
		return TokenResponse{}, apperror.BadRequest("username and password are required")
	}

	item, err := s.userProvider.FindByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, user.ErrUserNotFound) {
			return TokenResponse{}, apperror.Unauthorized("invalid username or password")
		}
		return TokenResponse{}, err
	}

	if !password.Compare(item.PasswordHash, req.Password) {
		return TokenResponse{}, apperror.Unauthorized("invalid username or password")
	}
	if item.Status != user.UserStatusActive {
		return TokenResponse{}, apperror.Forbidden("user is not allowed to login")
	}

	result, err := s.issueTokenPair(ctx, item)
	if err != nil {
		return TokenResponse{}, err
	}

	s.log.Info("user logged in", "user_id", item.ID, "username", item.Username)
	return result, nil
}

func (s *Service) Validate(ctx context.Context, accessToken string) (Identity, error) {
	token, err := s.validateToken(ctx, accessToken, TokenTypeAccess)
	if err != nil {
		return Identity{}, err
	}

	item, err := s.userProvider.FindByID(ctx, token.UserID)
	if err != nil {
		if errors.Is(err, user.ErrUserNotFound) {
			return Identity{}, apperror.Unauthorized("invalid token")
		}
		return Identity{}, err
	}
	if item.Status != user.UserStatusActive {
		return Identity{}, apperror.Forbidden("user is not allowed to access")
	}

	return Identity{
		User:        item.ToResponse(),
		AccessToken: accessToken,
	}, nil
}

func (s *Service) Logout(ctx context.Context, accessToken string) error {
	tokenHash := hashToken(accessToken)
	if err := s.tokenRepo.RevokeByHash(ctx, tokenHash, s.now()); err != nil {
		if errors.Is(err, ErrTokenNotFound) {
			return apperror.Unauthorized("invalid token")
		}
		return err
	}

	s.log.Info("user logged out", "token_preview", previewToken(accessToken))
	return nil
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (TokenResponse, error) {
	token, err := s.validateToken(ctx, refreshToken, TokenTypeRefresh)
	if err != nil {
		return TokenResponse{}, err
	}

	item, err := s.userProvider.FindByID(ctx, token.UserID)
	if err != nil {
		if errors.Is(err, user.ErrUserNotFound) {
			return TokenResponse{}, apperror.Unauthorized("invalid token")
		}
		return TokenResponse{}, err
	}
	if item.Status != user.UserStatusActive {
		return TokenResponse{}, apperror.Forbidden("user is not allowed to refresh token")
	}

	if err := s.tokenRepo.RevokeByHash(ctx, token.TokenHash, s.now()); err != nil {
		if !errors.Is(err, ErrTokenNotFound) {
			return TokenResponse{}, err
		}
	}

	return s.issueTokenPair(ctx, item)
}

func (s *Service) issueTokenPair(ctx context.Context, item user.User) (TokenResponse, error) {
	now := s.now()

	accessPlain, err := newPlainToken()
	if err != nil {
		return TokenResponse{}, err
	}
	refreshPlain, err := newPlainToken()
	if err != nil {
		return TokenResponse{}, err
	}

	accessToken := Token{
		UserID:       item.ID,
		TokenHash:    hashToken(accessPlain),
		TokenPreview: previewToken(accessPlain),
		Type:         TokenTypeAccess,
		IssuedAt:     now,
		ExpiresAt:    now.Add(s.accessTTL),
	}
	refreshToken := Token{
		UserID:       item.ID,
		TokenHash:    hashToken(refreshPlain),
		TokenPreview: previewToken(refreshPlain),
		Type:         TokenTypeRefresh,
		IssuedAt:     now,
		ExpiresAt:    now.Add(s.refreshTTL),
	}

	accessToken, err = s.tokenRepo.Create(ctx, accessToken)
	if err != nil {
		return TokenResponse{}, err
	}
	refreshToken, err = s.tokenRepo.Create(ctx, refreshToken)
	if err != nil {
		return TokenResponse{}, err
	}

	s.log.Info("token pair issued", "access", accessToken.String(), "refresh", refreshToken.String())
	return TokenResponse{
		AccessToken:      accessPlain,
		RefreshToken:     refreshPlain,
		TokenType:        TokenTypeBearer,
		ExpiresAt:        accessToken.ExpiresAt,
		RefreshExpiresAt: refreshToken.ExpiresAt,
		User:             item.ToResponse(),
	}, nil
}

func (s *Service) validateToken(ctx context.Context, plain string, wantType string) (Token, error) {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return Token{}, apperror.Unauthorized("missing token")
	}

	item, err := s.tokenRepo.GetByHash(ctx, hashToken(plain))
	if err != nil {
		if errors.Is(err, ErrTokenNotFound) {
			return Token{}, apperror.Unauthorized("invalid token")
		}
		return Token{}, err
	}
	if item.Type != wantType {
		return Token{}, apperror.Unauthorized("invalid token")
	}
	if item.IsRevoked() {
		return Token{}, apperror.Unauthorized("token has been revoked")
	}
	if item.IsExpired(s.now()) {
		return Token{}, apperror.Unauthorized("token has expired")
	}
	return item, nil
}

func newPlainToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func hashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

func previewToken(plain string) string {
	plain = strings.TrimSpace(plain)
	if len(plain) <= 12 {
		return plain
	}
	return plain[:6] + "..." + plain[len(plain)-4:]
}
