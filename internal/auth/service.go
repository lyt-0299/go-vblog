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
	defaultBcryptWorkers   = 4
	defaultBcryptWait      = 250 * time.Millisecond
)

const dummyPasswordHash = "$2a$10$7EqJtq98hPqEX7fNZaFWoO5G8qJ5QnP5p4zT2uQxYwQ6lG0Pq3v6a"

type Service struct {
	userProvider UserProvider
	tokenRepo    Repository
	log          *slog.Logger
	accessTTL    time.Duration
	refreshTTL   time.Duration
	now          func() time.Time
	loginGuard   LoginFailureStore
	bcryptGate   chan struct{}
	bcryptWait   time.Duration
}

// UserProvider 是 Auth 模块读取用户身份数据所需的最小契约。
// 正常运行时由 *user.Service 实现，单元测试中可替换为 fake。
type UserProvider interface {
	FindByUsername(context.Context, string) (user.User, error)
	FindByID(context.Context, uint) (user.User, error)
}

// NewService 注入用户查询、Token 仓库和日志依赖。
func NewService(userProvider UserProvider, tokenRepo Repository, log *slog.Logger) *Service {
	guard, err := NewMemoryLoginFailureStore(DefaultLoginGuardConfig())
	if err != nil {
		panic(err)
	}
	return &Service{
		userProvider: userProvider,
		tokenRepo:    tokenRepo,
		log:          log,
		accessTTL:    DefaultAccessTokenTTL,
		refreshTTL:   DefaultRefreshTokenTTL,
		now:          time.Now,
		loginGuard:   guard,
		bcryptGate:   make(chan struct{}, defaultBcryptWorkers),
		bcryptWait:   defaultBcryptWait,
	}
}

// ConfigureLoginProtection replaces the process-local teaching store with a
// shared implementation such as Redis and sets the bcrypt concurrency budget.
func (s *Service) ConfigureLoginProtection(store LoginFailureStore, maxConcurrent int, wait time.Duration) error {
	if store == nil || maxConcurrent <= 0 || wait <= 0 {
		return errors.New("login failure store, positive concurrency and wait are required")
	}
	s.loginGuard = store
	s.bcryptGate = make(chan struct{}, maxConcurrent)
	s.bcryptWait = wait
	return nil
}

func (s *Service) Login(ctx context.Context, req LoginRequest) (TokenResponse, error) {
	username := strings.TrimSpace(req.Username)
	if username == "" || strings.TrimSpace(req.Password) == "" {
		return TokenResponse{}, apperror.BadRequest("username and password are required")
	}
	clientIP := strings.TrimSpace(req.ClientIP)
	if clientIP == "" {
		clientIP = "unknown"
	}
	if err := s.loginGuard.Check(ctx, username, clientIP, s.now()); err != nil {
		if errors.Is(err, ErrLoginTemporarilyLocked) || errors.Is(err, ErrLoginRateLimited) {
			s.log.Warn("login rejected by guard", "username", username, "client_ip", clientIP, "reason", err)
			return TokenResponse{}, apperror.Unauthorized("invalid username or password")
		}
		return TokenResponse{}, apperror.ServiceUnavailable("login protection unavailable")
	}

	item, err := s.userProvider.FindByUsername(ctx, username)
	if err != nil {
		if !errors.Is(err, user.ErrUserNotFound) {
			return TokenResponse{}, err
		}
	}
	if err := s.acquireBcrypt(ctx); err != nil {
		return TokenResponse{}, err
	}
	hash := item.PasswordHash
	if errors.Is(err, user.ErrUserNotFound) {
		hash = dummyPasswordHash
	}
	passwordMatches := password.Compare(hash, req.Password)
	s.releaseBcrypt()
	if errors.Is(err, user.ErrUserNotFound) || !passwordMatches || item.Status != user.UserStatusActive {
		if guardErr := s.loginGuard.RecordFailure(ctx, username, clientIP, s.now()); guardErr != nil {
			s.log.Error("record login failure failed", "username", username, "client_ip", clientIP, "error", guardErr)
			return TokenResponse{}, apperror.ServiceUnavailable("login protection unavailable")
		}
		s.log.Warn("login credentials rejected", "username", username, "client_ip", clientIP, "user_found", !errors.Is(err, user.ErrUserNotFound), "user_status", item.Status)
		return TokenResponse{}, apperror.Unauthorized("invalid username or password")
	}
	if err := s.loginGuard.RecordSuccess(ctx, username, clientIP, s.now()); err != nil {
		return TokenResponse{}, apperror.ServiceUnavailable("login protection unavailable")
	}

	result, err := s.issueTokenPair(ctx, item)
	if err != nil {
		return TokenResponse{}, err
	}

	s.log.Info("user logged in", "user_id", item.ID, "username", item.Username)
	return result, nil
}

func (s *Service) acquireBcrypt(ctx context.Context) error {
	timer := time.NewTimer(s.bcryptWait)
	defer timer.Stop()
	select {
	case s.bcryptGate <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return apperror.ServiceUnavailable("login service is busy")
	}
}

func (s *Service) releaseBcrypt() { <-s.bcryptGate }

func (s *Service) UnlockLogin(ctx context.Context, username string) error {
	return s.loginGuard.Unlock(ctx, strings.TrimSpace(username))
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
	token, err := s.validateToken(ctx, accessToken, TokenTypeAccess)
	if err != nil {
		return err
	}
	if sessions, ok := s.tokenRepo.(SessionRepository); ok {
		err = sessions.RevokeSession(ctx, token.SessionID, s.now())
	} else {
		err = s.tokenRepo.RevokeByHash(ctx, token.TokenHash, s.now())
	}
	if err != nil {
		if errors.Is(err, ErrTokenNotFound) {
			return apperror.Unauthorized("invalid token")
		}
		return err
	}

	s.log.Info("user logged out", "token_preview", previewToken(accessToken))
	return nil
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (TokenResponse, error) {
	plain := strings.TrimSpace(refreshToken)
	if plain == "" {
		return TokenResponse{}, apperror.Unauthorized("missing token")
	}
	token, err := s.tokenRepo.GetByHash(ctx, hashToken(plain))
	if err != nil {
		return TokenResponse{}, apperror.Unauthorized("invalid token")
	}
	if token.Type != TokenTypeRefresh || token.IsExpired(s.now()) {
		return TokenResponse{}, apperror.Unauthorized("invalid token")
	}
	sessions, supportsSessions := s.tokenRepo.(SessionRepository)
	if token.IsRevoked() {
		if supportsSessions {
			_ = sessions.RevokeFamily(ctx, token.FamilyID, s.now())
		}
		return TokenResponse{}, apperror.Unauthorized("refresh token reuse detected")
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

	if !supportsSessions {
		if err := s.tokenRepo.RevokeByHash(ctx, token.TokenHash, s.now()); err != nil {
			return TokenResponse{}, err
		}
		return s.issueTokenPair(ctx, item)
	}
	result, access, nextRefresh, err := s.buildTokenPair(item, token.SessionID, token.FamilyID, token.TokenHash)
	if err != nil {
		return TokenResponse{}, err
	}
	access, nextRefresh, err = sessions.RotateRefresh(ctx, token.TokenHash, s.now(), access, nextRefresh)
	if errors.Is(err, ErrRefreshReused) {
		_ = sessions.RevokeFamily(ctx, token.FamilyID, s.now())
		return TokenResponse{}, apperror.Unauthorized("refresh token reuse detected")
	}
	if err != nil {
		return TokenResponse{}, err
	}
	result.ExpiresAt, result.RefreshExpiresAt = access.ExpiresAt, nextRefresh.ExpiresAt
	return result, nil
}

func (s *Service) issueTokenPair(ctx context.Context, item user.User) (TokenResponse, error) {
	sessionID, err := newPlainToken()
	if err != nil {
		return TokenResponse{}, err
	}
	familyID, err := newPlainToken()
	if err != nil {
		return TokenResponse{}, err
	}
	result, accessToken, refreshToken, err := s.buildTokenPair(item, sessionID, familyID, "")
	if err != nil {
		return TokenResponse{}, err
	}

	accessToken, err = s.tokenRepo.Create(ctx, accessToken)
	if err != nil {
		return TokenResponse{}, err
	}
	refreshToken, err = s.tokenRepo.Create(ctx, refreshToken)
	if err != nil {
		return TokenResponse{}, err
	}

	s.log.Info("token pair issued", "access", accessToken.String(), "refresh", refreshToken.String(), "session_id", sessionID)
	result.ExpiresAt, result.RefreshExpiresAt = accessToken.ExpiresAt, refreshToken.ExpiresAt
	return result, nil
}

func (s *Service) buildTokenPair(item user.User, sessionID, familyID, parentHash string) (TokenResponse, Token, Token, error) {
	now := s.now()
	accessPlain, err := newPlainToken()
	if err != nil {
		return TokenResponse{}, Token{}, Token{}, err
	}
	refreshPlain, err := newPlainToken()
	if err != nil {
		return TokenResponse{}, Token{}, Token{}, err
	}

	accessToken := Token{
		UserID:       item.ID,
		TokenHash:    hashToken(accessPlain),
		TokenPreview: previewToken(accessPlain),
		Type:         TokenTypeAccess,
		SessionID:    sessionID,
		FamilyID:     familyID,
		ParentHash:   parentHash,
		IssuedAt:     now,
		ExpiresAt:    now.Add(s.accessTTL),
	}
	refreshToken := Token{
		UserID:       item.ID,
		TokenHash:    hashToken(refreshPlain),
		TokenPreview: previewToken(refreshPlain),
		Type:         TokenTypeRefresh,
		SessionID:    sessionID,
		FamilyID:     familyID,
		ParentHash:   parentHash,
		IssuedAt:     now,
		ExpiresAt:    now.Add(s.refreshTTL),
	}

	return TokenResponse{
		AccessToken:      accessPlain,
		RefreshToken:     refreshPlain,
		TokenType:        TokenTypeBearer,
		ExpiresAt:        accessToken.ExpiresAt,
		RefreshExpiresAt: refreshToken.ExpiresAt,
		User:             item.ToResponse(),
	}, accessToken, refreshToken, nil
}

func (s *Service) LogoutAll(ctx context.Context, userID uint) error {
	sessions, ok := s.tokenRepo.(SessionRepository)
	if !ok {
		return errors.New("token repository does not support session revocation")
	}
	return sessions.RevokeUserSessions(ctx, userID, s.now())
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
