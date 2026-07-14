package rbac

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"vblog-stage1-book-api/internal/pkg/apperror"
)

type fakeRepository struct {
	codes                   []string
	codesErr                error
	scopes                  []string
	scopeErr                error
	userExists              bool
	missingRoleIDs          []uint
	missingPermissionIDs    []uint
	role                    Role
	resource                string
	newScopes               []string
	replacedPermissionIDs   []uint
	replacedUserRoleIDs     []uint
	replacedPermissionsCall bool
	replacedUserRolesCall   bool
}

func (f *fakeRepository) PermissionCodes(context.Context, uint) ([]string, error) {
	if f.codesErr != nil {
		return nil, f.codesErr
	}
	return append([]string(nil), f.codes...), nil
}
func (f *fakeRepository) ScopeValues(context.Context, uint, string) ([]string, error) {
	if f.scopeErr != nil {
		return nil, f.scopeErr
	}
	return append([]string(nil), f.scopes...), nil
}
func (f *fakeRepository) UserExists(context.Context, uint) (bool, error) {
	return f.userExists, nil
}
func (f *fakeRepository) MissingRoleIDs(context.Context, []uint) ([]uint, error) {
	return append([]uint(nil), f.missingRoleIDs...), nil
}
func (f *fakeRepository) MissingPermissionIDs(context.Context, []uint) ([]uint, error) {
	return append([]uint(nil), f.missingPermissionIDs...), nil
}
func (f *fakeRepository) ListRoles(context.Context) ([]Role, error)             { return nil, nil }
func (f *fakeRepository) ListPermissions(context.Context) ([]Permission, error) { return nil, nil }
func (f *fakeRepository) CreateRole(_ context.Context, role *Role, _ []uint) error {
	role.ID = 1
	f.role = *role
	return nil
}
func (f *fakeRepository) ReplaceRolePermissions(_ context.Context, _ uint, values []uint) error {
	f.replacedPermissionsCall = true
	f.replacedPermissionIDs = append([]uint(nil), values...)
	return nil
}
func (f *fakeRepository) ReplaceRoleScopes(_ context.Context, _ uint, resource string, values []string) error {
	f.resource = resource
	f.newScopes = append([]string(nil), values...)
	return nil
}
func (f *fakeRepository) ReplaceUserRoles(_ context.Context, _ uint, values []uint) error {
	f.replacedUserRolesCall = true
	f.replacedUserRoleIDs = append([]uint(nil), values...)
	return nil
}
func (f *fakeRepository) Seed(context.Context, []Permission, []Role) error { return nil }
func (f *fakeRepository) BootstrapFirstAdmin(context.Context) error        { return nil }

func TestHasPermission(t *testing.T) {
	service := NewService(&fakeRepository{codes: []string{"cmdb:host:list", "rbac:role:list"}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	allowed, err := service.HasPermission(context.Background(), 7, "rbac:role:list")
	if err != nil || !allowed {
		t.Fatalf("allowed=%v error=%v", allowed, err)
	}
	allowed, err = service.HasPermission(context.Background(), 7, "rbac:role:create")
	if err != nil || allowed {
		t.Fatalf("allowed=%v error=%v", allowed, err)
	}

	service = NewService(&fakeRepository{codes: []string{"*"}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	allowed, err = service.HasPermission(context.Background(), 7, "rbac:role:list")
	if err != nil || allowed {
		t.Fatalf("unregistered wildcard allowed=%v error=%v", allowed, err)
	}
}

func TestPermissionDependencyFailureIsNotARegularDenial(t *testing.T) {
	service := NewService(
		&fakeRepository{codesErr: errors.New("database down")},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	allowed, err := service.HasPermission(context.Background(), 7, PermissionRBACRoleList)
	appErr, ok := apperror.From(err)
	if allowed || !ok || appErr.HTTPStatus != http.StatusInternalServerError {
		t.Fatalf("allowed=%v error=%v", allowed, err)
	}
}

func TestCreateRoleNormalizesCode(t *testing.T) {
	repo := &fakeRepository{}
	service := NewService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))
	role, err := service.CreateRole(context.Background(), CreateRoleRequest{Code: " Operator ", Name: "运维人员"})
	if err != nil {
		t.Fatal(err)
	}
	if role.Code != "operator" || repo.role.Code != "operator" {
		t.Fatalf("unexpected role: %#v", role)
	}
}

func TestDecideReturnsPermissionAndScope(t *testing.T) {
	repo := &fakeRepository{
		codes:  []string{"cmdb:host:list"},
		scopes: []string{"test", "prod", "prod"},
	}
	service := NewService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))

	decision, err := service.Decide(context.Background(), 7, "cmdb:host:list", "environment")
	if err != nil {
		t.Fatal(err)
	}
	if !decision.Allowed || len(decision.Scope) != 2 || decision.Scope[0] != "prod" || decision.Scope[1] != "test" {
		t.Fatalf("unexpected decision: %#v", decision)
	}
}

func TestDecideDoesNotHideScopeDependencyFailure(t *testing.T) {
	service := NewService(&fakeRepository{
		codes: []string{"cmdb:host:list"}, scopeErr: errors.New("database down"),
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))

	if _, err := service.Decide(context.Background(), 7, "cmdb:host:list", "environment"); err == nil {
		t.Fatal("expected scope dependency error")
	}
}

func TestReplaceRoleScopesNormalizesValues(t *testing.T) {
	repo := &fakeRepository{}
	service := NewService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))

	err := service.ReplaceRoleScopes(context.Background(), 3, ReplaceRoleScopesRequest{
		Resource: " Environment ", Values: []string{" Prod ", "prod", "TEST"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if repo.resource != "environment" || len(repo.newScopes) != 2 || repo.newScopes[0] != "prod" || repo.newScopes[1] != "test" {
		t.Fatalf("resource=%q scopes=%v", repo.resource, repo.newScopes)
	}
}

func TestReplaceRoleScopesRejectsWildcardMixedWithSpecificValues(t *testing.T) {
	service := NewService(&fakeRepository{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	err := service.ReplaceRoleScopes(context.Background(), 3, ReplaceRoleScopesRequest{
		Resource: "environment",
		Values:   []string{"*", "prod"},
	})
	if err == nil {
		t.Fatal("expected mixed wildcard scope to be rejected")
	}
}

func TestReplaceRoleScopesRejectsEmptyValues(t *testing.T) {
	service := NewService(&fakeRepository{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	err := service.ReplaceRoleScopes(context.Background(), 3, ReplaceRoleScopesRequest{
		Resource: "environment",
		Values:   []string{},
	})
	appErr, ok := apperror.From(err)
	if !ok || appErr.HTTPStatus != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty scope, got %v", err)
	}
}

func TestEmptySlicesExplicitlyClearPermissionAndRoleBindings(t *testing.T) {
	repo := &fakeRepository{userExists: true}
	service := NewService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))

	if err := service.ReplaceRolePermissions(context.Background(), 3, []uint{}); err != nil {
		t.Fatal(err)
	}
	if !repo.replacedPermissionsCall || len(repo.replacedPermissionIDs) != 0 {
		t.Fatalf("permission clear was not forwarded: %#v", repo.replacedPermissionIDs)
	}

	if err := service.ReplaceUserRoles(context.Background(), 7, []uint{}); err != nil {
		t.Fatal(err)
	}
	if !repo.replacedUserRolesCall || len(repo.replacedUserRoleIDs) != 0 {
		t.Fatalf("role clear was not forwarded: %#v", repo.replacedUserRoleIDs)
	}
}

func TestCreateRoleRejectsUnknownPermissionIDs(t *testing.T) {
	service := NewService(&fakeRepository{missingPermissionIDs: []uint{99}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	_, err := service.CreateRole(context.Background(), CreateRoleRequest{
		Code: "operator", Name: "运维人员", PermissionIDs: []uint{1, 99},
	})
	appErr, ok := apperror.From(err)
	if !ok || appErr.HTTPStatus != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown permission IDs, got %v", err)
	}
}

func TestRequestIDsRejectZeroAndDeduplicate(t *testing.T) {
	if _, err := normalizeRequestIDs([]uint{1, 0, 2}); err == nil {
		t.Fatal("zero ID must be rejected instead of silently discarded")
	}
	got, err := normalizeRequestIDs([]uint{3, 1, 3, 1})
	if err != nil {
		t.Fatal(err)
	}
	want := []uint{3, 1}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("normalized IDs=%v want=%v", got, want)
	}
}

func TestRequestIDsRejectOversizedInternalCall(t *testing.T) {
	values := make([]uint, maxBindingIDs+1)
	for index := range values {
		values[index] = uint(index + 1)
	}
	if _, err := normalizeRequestIDs(values); err == nil {
		t.Fatal("internal callers must not bypass the batch size limit")
	}
}

func TestReplaceUserRolesValidatesTargetsBeforeWriting(t *testing.T) {
	tests := []struct {
		name       string
		repo       *fakeRepository
		wantStatus int
	}{
		{name: "unknown user", repo: &fakeRepository{}, wantStatus: http.StatusNotFound},
		{name: "unknown role", repo: &fakeRepository{userExists: true, missingRoleIDs: []uint{88}}, wantStatus: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := NewService(tt.repo, slog.New(slog.NewTextHandler(io.Discard, nil)))
			err := service.ReplaceUserRoles(context.Background(), 7, []uint{2, 88})
			appErr, ok := apperror.From(err)
			if !ok || appErr.HTTPStatus != tt.wantStatus {
				t.Fatalf("expected status %d, got %v", tt.wantStatus, err)
			}
		})
	}
}
