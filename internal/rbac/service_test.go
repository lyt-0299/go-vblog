package rbac

import (
	"context"
	"io"
	"log/slog"
	"testing"
)

type fakeRepository struct {
	codes []string
	role  Role
}

func (f *fakeRepository) PermissionCodes(context.Context, uint) ([]string, error) {
	return append([]string(nil), f.codes...), nil
}
func (f *fakeRepository) ListRoles(context.Context) ([]Role, error)             { return nil, nil }
func (f *fakeRepository) ListPermissions(context.Context) ([]Permission, error) { return nil, nil }
func (f *fakeRepository) CreateRole(_ context.Context, role *Role, _ []uint) error {
	role.ID = 1
	f.role = *role
	return nil
}
func (f *fakeRepository) ReplaceRolePermissions(context.Context, uint, []uint) error { return nil }
func (f *fakeRepository) ReplaceUserRoles(context.Context, uint, []uint) error       { return nil }
func (f *fakeRepository) Seed(context.Context, []Permission, []Role) error           { return nil }
func (f *fakeRepository) BootstrapFirstAdmin(context.Context) error                  { return nil }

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
