package rbac

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
)

type fakeRepository struct {
	codes     []string
	scopes    []string
	scopeErr  error
	role      Role
	resource  string
	newScopes []string
}

func (f *fakeRepository) PermissionCodes(context.Context, uint) ([]string, error) {
	return append([]string(nil), f.codes...), nil
}
func (f *fakeRepository) ScopeValues(context.Context, uint, string) ([]string, error) {
	if f.scopeErr != nil {
		return nil, f.scopeErr
	}
	return append([]string(nil), f.scopes...), nil
}
func (f *fakeRepository) ListRoles(context.Context) ([]Role, error)             { return nil, nil }
func (f *fakeRepository) ListPermissions(context.Context) ([]Permission, error) { return nil, nil }
func (f *fakeRepository) CreateRole(_ context.Context, role *Role, _ []uint) error {
	role.ID = 1
	f.role = *role
	return nil
}
func (f *fakeRepository) ReplaceRolePermissions(context.Context, uint, []uint) error { return nil }
func (f *fakeRepository) ReplaceRoleScopes(_ context.Context, _ uint, resource string, values []string) error {
	f.resource = resource
	f.newScopes = append([]string(nil), values...)
	return nil
}
func (f *fakeRepository) ReplaceUserRoles(context.Context, uint, []uint) error { return nil }
func (f *fakeRepository) Seed(context.Context, []Permission, []Role) error     { return nil }
func (f *fakeRepository) BootstrapFirstAdmin(context.Context) error            { return nil }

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
