package user

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"vblog-stage1-book-api/internal/pkg/password"
)

func TestServiceCreateUser(t *testing.T) {
	svc, repo := newTestServiceWithRepo()

	created, err := svc.Create(context.Background(), CreateUserRequest{
		Username:    " admin ",
		Password:    "admin123",
		DisplayName: "管理员",
		Email:       "admin@example.com",
	})
	if err != nil {
		t.Fatalf("create user failed: %v", err)
	}
	if created.ID == 0 {
		t.Fatal("expected created user id")
	}
	if created.Username != "admin" {
		t.Fatalf("expected trimmed username admin, got %s", created.Username)
	}
	if created.Status != UserStatusActive {
		t.Fatalf("expected status active, got %s", created.Status)
	}

	saved := repo.items[created.ID]
	if saved.PasswordHash == "admin123" {
		t.Fatal("expected password hash, got plain password")
	}
	if !password.Compare(saved.PasswordHash, "admin123") {
		t.Fatal("expected password hash to match plain password")
	}
}

func TestServiceRejectDuplicateUsername(t *testing.T) {
	svc, _ := newTestServiceWithRepo()
	req := CreateUserRequest{
		Username:    "admin",
		Password:    "admin123",
		DisplayName: "管理员",
	}

	if _, err := svc.Create(context.Background(), req); err != nil {
		t.Fatalf("first create failed: %v", err)
	}
	if _, err := svc.Create(context.Background(), req); err == nil {
		t.Fatal("expected duplicate username error")
	}
}

func TestServiceRejectWeakPassword(t *testing.T) {
	svc, _ := newTestServiceWithRepo()

	_, err := svc.Create(context.Background(), CreateUserRequest{
		Username:    "admin",
		Password:    "123",
		DisplayName: "管理员",
	})
	if err == nil {
		t.Fatal("expected weak password error")
	}
}

func TestServiceRejectPasswordLongerThanBcryptByteLimit(t *testing.T) {
	svc, _ := newTestServiceWithRepo()

	// 25 个中文字符经 UTF-8 编码后是 75 字节，已经超过 bcrypt 上限。
	_, err := svc.Create(context.Background(), CreateUserRequest{
		Username:    "admin",
		Password:    strings.Repeat("密", 25),
		DisplayName: "管理员",
	})
	if err == nil {
		t.Fatal("expected password byte length error")
	}
}

func TestServiceListUsersByKeywordAndStatus(t *testing.T) {
	svc, _ := newTestServiceWithRepo()
	_, err := svc.Create(context.Background(), CreateUserRequest{
		Username:    "admin",
		Password:    "admin123",
		DisplayName: "管理员",
	})
	if err != nil {
		t.Fatalf("create admin failed: %v", err)
	}
	guest, err := svc.Create(context.Background(), CreateUserRequest{
		Username:    "guest",
		Password:    "guest123",
		DisplayName: "访客",
	})
	if err != nil {
		t.Fatalf("create guest failed: %v", err)
	}
	if _, err := svc.ChangeStatus(context.Background(), guest.ID, ChangeUserStatusRequest{Status: UserStatusDisabled}); err != nil {
		t.Fatalf("change guest status failed: %v", err)
	}

	list, err := svc.List(context.Background(), ListUsersQuery{Keyword: "guest", Status: UserStatusDisabled, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("list users failed: %v", err)
	}
	if list.Total != 1 {
		t.Fatalf("expected total 1, got %d", list.Total)
	}
	if list.Items[0].Username != "guest" {
		t.Fatalf("expected guest, got %s", list.Items[0].Username)
	}
}

func TestServiceChangeStatus(t *testing.T) {
	svc, _ := newTestServiceWithRepo()

	created, err := svc.Create(context.Background(), CreateUserRequest{
		Username:    "admin",
		Password:    "admin123",
		DisplayName: "管理员",
	})
	if err != nil {
		t.Fatalf("create user failed: %v", err)
	}

	updated, err := svc.ChangeStatus(context.Background(), created.ID, ChangeUserStatusRequest{
		Status: UserStatusDisabled,
	})
	if err != nil {
		t.Fatalf("change status failed: %v", err)
	}
	if updated.Status != UserStatusDisabled {
		t.Fatalf("expected disabled, got %s", updated.Status)
	}
}

func TestServiceRejectSameStatus(t *testing.T) {
	svc, _ := newTestServiceWithRepo()

	created, err := svc.Create(context.Background(), CreateUserRequest{
		Username:    "admin",
		Password:    "admin123",
		DisplayName: "管理员",
	})
	if err != nil {
		t.Fatalf("create user failed: %v", err)
	}

	if _, err := svc.ChangeStatus(context.Background(), created.ID, ChangeUserStatusRequest{
		Status: UserStatusActive,
	}); err == nil {
		t.Fatal("expected same status error")
	}
}

func TestServiceRejectInvalidStatus(t *testing.T) {
	svc, _ := newTestServiceWithRepo()

	created, err := svc.Create(context.Background(), CreateUserRequest{
		Username:    "admin",
		Password:    "admin123",
		DisplayName: "管理员",
	})
	if err != nil {
		t.Fatalf("create user failed: %v", err)
	}

	if _, err := svc.ChangeStatus(context.Background(), created.ID, ChangeUserStatusRequest{
		Status: "deleted",
	}); err == nil {
		t.Fatal("expected invalid status error")
	}
}

func newTestServiceWithRepo() (*Service, *fakeRepository) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := newFakeRepository()
	return NewService(repo, log), repo
}

type fakeRepository struct {
	nextID uint
	items  map[uint]User
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		nextID: 1,
		items:  make(map[uint]User),
	}
}

func (r *fakeRepository) Create(ctx context.Context, item User) (User, error) {
	for _, existing := range r.items {
		if existing.Username == item.Username {
			return User{}, ErrUserConflict
		}
	}

	now := time.Now()
	item.ID = r.nextID
	item.CreatedAt = now
	item.UpdatedAt = now
	r.items[item.ID] = item
	r.nextID++
	return item, nil
}

func (r *fakeRepository) GetByID(ctx context.Context, id uint) (User, error) {
	item, ok := r.items[id]
	if !ok {
		return User{}, ErrUserNotFound
	}
	return item, nil
}

func (r *fakeRepository) GetByUsername(ctx context.Context, username string) (User, error) {
	for _, item := range r.items {
		if item.Username == username {
			return item, nil
		}
	}
	return User{}, ErrUserNotFound
}

func (r *fakeRepository) List(ctx context.Context, query ListUsersQuery) ([]User, int64, error) {
	keyword := strings.ToLower(query.Keyword)
	items := make([]User, 0, len(r.items))
	for _, item := range r.items {
		matchedKeyword := keyword == "" ||
			strings.Contains(strings.ToLower(item.Username), keyword) ||
			strings.Contains(strings.ToLower(item.DisplayName), keyword) ||
			strings.Contains(strings.ToLower(item.Email), keyword)
		matchedStatus := query.Status == "" || item.Status == query.Status
		if matchedKeyword && matchedStatus {
			items = append(items, item)
		}
	}

	total := int64(len(items))
	start := (query.Page - 1) * query.PageSize
	if start >= len(items) {
		return []User{}, total, nil
	}
	end := start + query.PageSize
	if end > len(items) {
		end = len(items)
	}
	return items[start:end], total, nil
}

func (r *fakeRepository) Update(ctx context.Context, item User) (User, error) {
	if _, ok := r.items[item.ID]; !ok {
		return User{}, ErrUserNotFound
	}
	item.UpdatedAt = time.Now()
	r.items[item.ID] = item
	return item, nil
}

func (r *fakeRepository) ChangeStatus(ctx context.Context, id uint, status string) (User, error) {
	item, ok := r.items[id]
	if !ok {
		return User{}, ErrUserNotFound
	}
	item.Status = status
	item.UpdatedAt = time.Now()
	r.items[id] = item
	return item, nil
}

func (r *fakeRepository) ExistsUsername(ctx context.Context, username string) (bool, error) {
	for _, item := range r.items {
		if item.Username == username {
			return true, nil
		}
	}
	return false, nil
}
