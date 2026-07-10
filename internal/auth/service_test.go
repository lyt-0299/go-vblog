package auth

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/password"
	"vblog-stage1-book-api/internal/user"
)

func TestServiceLoginIssuesTokenPair(t *testing.T) {
	svc, userRepo, tokenRepo := newTestAuthService()
	addTestUser(t, userRepo, "admin", "admin123", user.UserStatusActive)

	result, err := svc.Login(context.Background(), LoginRequest{
		Username: " admin ",
		Password: "admin123",
	})
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}
	if result.AccessToken == "" {
		t.Fatal("expected access token")
	}
	if result.RefreshToken == "" {
		t.Fatal("expected refresh token")
	}
	if result.TokenType != TokenTypeBearer {
		t.Fatalf("expected token type Bearer, got %s", result.TokenType)
	}
	if result.User.Username != "admin" {
		t.Fatalf("expected admin user, got %s", result.User.Username)
	}
	if tokenRepo.countByType(TokenTypeAccess) != 1 {
		t.Fatalf("expected one access token, got %d", tokenRepo.countByType(TokenTypeAccess))
	}
	if tokenRepo.countByType(TokenTypeRefresh) != 1 {
		t.Fatalf("expected one refresh token, got %d", tokenRepo.countByType(TokenTypeRefresh))
	}
	if _, ok := tokenRepo.items[result.AccessToken]; ok {
		t.Fatal("expected repository to store token hash instead of plain token")
	}
}

func TestServiceLoginRejectsWrongPassword(t *testing.T) {
	svc, userRepo, _ := newTestAuthService()
	addTestUser(t, userRepo, "admin", "admin123", user.UserStatusActive)

	_, err := svc.Login(context.Background(), LoginRequest{
		Username: "admin",
		Password: "wrong123",
	})
	if err == nil {
		t.Fatal("expected login error")
	}
	if appErr, ok := apperror.From(err); !ok || appErr.HTTPStatus != 401 {
		t.Fatalf("expected 401 app error, got %v", err)
	}
}

func TestServiceLoginRejectsDisabledUser(t *testing.T) {
	svc, userRepo, _ := newTestAuthService()
	addTestUser(t, userRepo, "admin", "admin123", user.UserStatusDisabled)

	_, err := svc.Login(context.Background(), LoginRequest{
		Username: "admin",
		Password: "admin123",
	})
	if err == nil {
		t.Fatal("expected disabled user error")
	}
	if appErr, ok := apperror.From(err); !ok || appErr.HTTPStatus != 403 {
		t.Fatalf("expected 403 app error, got %v", err)
	}
}

func TestServiceValidateAcceptsAccessToken(t *testing.T) {
	svc, userRepo, _ := newTestAuthService()
	addTestUser(t, userRepo, "admin", "admin123", user.UserStatusActive)

	result, err := svc.Login(context.Background(), LoginRequest{
		Username: "admin",
		Password: "admin123",
	})
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}

	identity, err := svc.Validate(context.Background(), result.AccessToken)
	if err != nil {
		t.Fatalf("validate failed: %v", err)
	}
	if identity.User.Username != "admin" {
		t.Fatalf("expected admin identity, got %s", identity.User.Username)
	}
	if identity.AccessToken != result.AccessToken {
		t.Fatal("expected identity to keep current access token")
	}
}

func TestServiceLogoutRevokesAccessToken(t *testing.T) {
	svc, userRepo, _ := newTestAuthService()
	addTestUser(t, userRepo, "admin", "admin123", user.UserStatusActive)

	result, err := svc.Login(context.Background(), LoginRequest{
		Username: "admin",
		Password: "admin123",
	})
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}

	if err := svc.Logout(context.Background(), result.AccessToken); err != nil {
		t.Fatalf("logout failed: %v", err)
	}
	if _, err := svc.Validate(context.Background(), result.AccessToken); err == nil {
		t.Fatal("expected revoked access token to be invalid")
	}
}

func TestServiceRefreshRotatesRefreshToken(t *testing.T) {
	svc, userRepo, _ := newTestAuthService()
	addTestUser(t, userRepo, "admin", "admin123", user.UserStatusActive)

	first, err := svc.Login(context.Background(), LoginRequest{
		Username: "admin",
		Password: "admin123",
	})
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}

	second, err := svc.Refresh(context.Background(), first.RefreshToken)
	if err != nil {
		t.Fatalf("refresh failed: %v", err)
	}
	if second.AccessToken == "" || second.RefreshToken == "" {
		t.Fatal("expected refreshed token pair")
	}
	if second.RefreshToken == first.RefreshToken {
		t.Fatal("expected refresh token rotation")
	}
	if _, err := svc.Refresh(context.Background(), first.RefreshToken); err == nil {
		t.Fatal("expected old refresh token to be revoked")
	}
}

func newTestAuthService() (*Service, *fakeUserRepository, *fakeTokenRepository) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	userRepo := newFakeUserRepository()
	tokenRepo := newFakeTokenRepository()
	svc := NewService(userRepo, tokenRepo, log)
	svc.now = func() time.Time {
		return time.Date(2026, 7, 9, 10, 0, 0, 0, time.UTC)
	}
	return svc, userRepo, tokenRepo
}

func addTestUser(t *testing.T, repo *fakeUserRepository, username string, plainPassword string, status string) user.User {
	t.Helper()

	hashed, err := password.Hash(plainPassword)
	if err != nil {
		t.Fatalf("hash password failed: %v", err)
	}
	item := user.User{
		ID:           repo.nextID,
		Username:     username,
		PasswordHash: hashed,
		DisplayName:  username,
		Status:       status,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}
	repo.items[item.ID] = item
	repo.nextID++
	return item
}

type fakeUserRepository struct {
	nextID uint
	items  map[uint]user.User
}

func newFakeUserRepository() *fakeUserRepository {
	return &fakeUserRepository{
		nextID: 1,
		items:  make(map[uint]user.User),
	}
}

func (r *fakeUserRepository) Create(ctx context.Context, item user.User) (user.User, error) {
	item.ID = r.nextID
	r.nextID++
	r.items[item.ID] = item
	return item, nil
}

func (r *fakeUserRepository) GetByID(ctx context.Context, id uint) (user.User, error) {
	item, ok := r.items[id]
	if !ok {
		return user.User{}, user.ErrUserNotFound
	}
	return item, nil
}

func (r *fakeUserRepository) FindByID(ctx context.Context, id uint) (user.User, error) {
	return r.GetByID(ctx, id)
}

func (r *fakeUserRepository) GetByUsername(ctx context.Context, username string) (user.User, error) {
	for _, item := range r.items {
		if item.Username == username {
			return item, nil
		}
	}
	return user.User{}, user.ErrUserNotFound
}

func (r *fakeUserRepository) FindByUsername(ctx context.Context, username string) (user.User, error) {
	return r.GetByUsername(ctx, username)
}

func (r *fakeUserRepository) List(ctx context.Context, query user.ListUsersQuery) ([]user.User, int64, error) {
	keyword := strings.ToLower(query.Keyword)
	items := make([]user.User, 0, len(r.items))
	for _, item := range r.items {
		if keyword == "" || strings.Contains(strings.ToLower(item.Username), keyword) {
			items = append(items, item)
		}
	}
	return items, int64(len(items)), nil
}

func (r *fakeUserRepository) Update(ctx context.Context, item user.User) (user.User, error) {
	r.items[item.ID] = item
	return item, nil
}

func (r *fakeUserRepository) ChangeStatus(ctx context.Context, id uint, status string) (user.User, error) {
	item, ok := r.items[id]
	if !ok {
		return user.User{}, user.ErrUserNotFound
	}
	item.Status = status
	r.items[id] = item
	return item, nil
}

func (r *fakeUserRepository) ExistsUsername(ctx context.Context, username string) (bool, error) {
	for _, item := range r.items {
		if item.Username == username {
			return true, nil
		}
	}
	return false, nil
}

type fakeTokenRepository struct {
	nextID uint
	items  map[string]Token
}

func newFakeTokenRepository() *fakeTokenRepository {
	return &fakeTokenRepository{
		nextID: 1,
		items:  make(map[string]Token),
	}
}

func (r *fakeTokenRepository) Create(ctx context.Context, item Token) (Token, error) {
	if _, exists := r.items[item.TokenHash]; exists {
		return Token{}, ErrTokenConflict
	}
	item.ID = r.nextID
	r.nextID++
	item.CreatedAt = time.Now()
	item.UpdatedAt = time.Now()
	r.items[item.TokenHash] = item
	return item, nil
}

func (r *fakeTokenRepository) GetByHash(ctx context.Context, tokenHash string) (Token, error) {
	item, ok := r.items[tokenHash]
	if !ok {
		return Token{}, ErrTokenNotFound
	}
	return item, nil
}

func (r *fakeTokenRepository) RevokeByHash(ctx context.Context, tokenHash string, revokedAt time.Time) error {
	item, ok := r.items[tokenHash]
	if !ok || item.RevokedAt != nil {
		return ErrTokenNotFound
	}
	item.RevokedAt = &revokedAt
	item.UpdatedAt = revokedAt
	r.items[tokenHash] = item
	return nil
}

func (r *fakeTokenRepository) countByType(tokenType string) int {
	total := 0
	for _, item := range r.items {
		if item.Type == tokenType {
			total++
		}
	}
	return total
}
