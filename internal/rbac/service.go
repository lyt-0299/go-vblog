package rbac

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strings"

	"vblog-stage1-book-api/internal/pkg/apperror"
)

var (
	codePattern       = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,31}$`)
	resourcePattern   = regexp.MustCompile(`^[a-z][a-z0-9_.-]{1,63}$`)
	scopeValuePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._:-]{0,127}$`)
)

const maxBindingIDs = 100

type Service struct {
	repo Repository
	log  *slog.Logger
}

var _ PermissionChecker = (*Service)(nil)

func NewService(repo Repository, log *slog.Logger) *Service { return &Service{repo: repo, log: log} }

func (s *Service) PermissionCodes(ctx context.Context, userID uint) ([]string, error) {
	codes, err := s.repo.PermissionCodes(ctx, userID)
	if err != nil {
		s.log.Error("load permissions failed", "user_id", userID, "error", err)
		return nil, apperror.Internal("load permissions failed")
	}
	sort.Strings(codes)
	return codes, nil
}

func (s *Service) HasPermission(ctx context.Context, userID uint, required string) (bool, error) {
	codes, err := s.PermissionCodes(ctx, userID)
	if err != nil {
		return false, err
	}
	return NewPermissionSet(codes).Has(strings.TrimSpace(required)), nil
}

func (s *Service) Decide(ctx context.Context, userID uint, permission, resource string) (DecisionResponse, error) {
	permission = strings.TrimSpace(permission)
	resource = strings.TrimSpace(strings.ToLower(resource))
	if permission == "" {
		return DecisionResponse{}, apperror.BadRequest("permission is required")
	}
	if resource != "" && !resourcePattern.MatchString(resource) {
		return DecisionResponse{}, apperror.BadRequest("invalid scope resource")
	}

	allowed, err := s.HasPermission(ctx, userID, permission)
	if err != nil {
		return DecisionResponse{}, err
	}
	decision := DecisionResponse{
		Allowed: allowed, Permission: permission, Resource: resource, Scope: []string{},
	}
	if !allowed || resource == "" {
		return decision, nil
	}

	// [接口方法] ScopeValues 由 GormRepository 联表查询；依赖故障不能伪装成空范围。
	values, err := s.repo.ScopeValues(ctx, userID, resource)
	if err != nil {
		s.log.Error("load data scope failed", "user_id", userID, "resource", resource, "error", err)
		return DecisionResponse{}, apperror.Internal("load data scope failed")
	}
	// Repository 正常会 Distinct；Service 再规范化一次，使 fake/远程实现也遵守稳定响应合同。
	normalized, err := normalizeScopeValues(values)
	if err != nil {
		s.log.Error("stored data scope is invalid", "user_id", userID, "resource", resource, "error", err)
		return DecisionResponse{}, apperror.Internal("stored data scope is invalid")
	}
	decision.Scope = normalized
	return decision, nil
}

func (s *Service) ListRoles(ctx context.Context) ([]Role, error) {
	items, err := s.repo.ListRoles(ctx)
	if err != nil {
		return nil, apperror.Internal("list roles failed")
	}
	return items, nil
}

func (s *Service) ListPermissions(ctx context.Context) ([]Permission, error) {
	items, err := s.repo.ListPermissions(ctx)
	if err != nil {
		return nil, apperror.Internal("list permissions failed")
	}
	return items, nil
}

func (s *Service) CreateRole(ctx context.Context, req CreateRoleRequest) (Role, error) {
	req.Code = strings.TrimSpace(strings.ToLower(req.Code))
	req.Name = strings.TrimSpace(req.Name)
	if !codePattern.MatchString(req.Code) {
		return Role{}, apperror.BadRequest("invalid role code")
	}
	if nameLength := len([]rune(req.Name)); nameLength < 2 || nameLength > 64 {
		return Role{}, apperror.BadRequest("role name length must be between 2 and 64 characters")
	}
	permissionIDs, err := normalizeRequestIDs(req.PermissionIDs)
	if err != nil {
		return Role{}, apperror.BadRequest(err.Error())
	}
	missing, err := s.repo.MissingPermissionIDs(ctx, permissionIDs)
	if err != nil {
		return Role{}, apperror.Internal("validate permissions failed")
	}
	if len(missing) > 0 {
		return Role{}, apperror.BadRequest(fmt.Sprintf("unknown permission_ids: %v", missing))
	}
	role := Role{Code: req.Code, Name: req.Name, Description: strings.TrimSpace(req.Description)}
	if err := s.repo.CreateRole(ctx, &role, permissionIDs); err != nil {
		if errors.Is(err, ErrRoleCodeDuplicated) {
			return Role{}, apperror.Conflict("role code already exists")
		}
		return Role{}, apperror.Internal("create role failed")
	}
	return role, nil
}

func (s *Service) ReplaceRolePermissions(ctx context.Context, roleID uint, permissionIDs []uint) error {
	permissionIDs, err := normalizeRequestIDs(permissionIDs)
	if err != nil {
		return apperror.BadRequest(err.Error())
	}
	missing, err := s.repo.MissingPermissionIDs(ctx, permissionIDs)
	if err != nil {
		return apperror.Internal("validate permissions failed")
	}
	if len(missing) > 0 {
		return apperror.BadRequest(fmt.Sprintf("unknown permission_ids: %v", missing))
	}
	if err := s.repo.ReplaceRolePermissions(ctx, roleID, permissionIDs); err != nil {
		if errors.Is(err, ErrRoleNotFound) {
			return apperror.NotFound("role not found")
		}
		return apperror.Internal("replace role permissions failed")
	}
	return nil
}

func (s *Service) ReplaceRoleScopes(ctx context.Context, roleID uint, req ReplaceRoleScopesRequest) error {
	resource := strings.TrimSpace(strings.ToLower(req.Resource))
	if !resourcePattern.MatchString(resource) {
		return apperror.BadRequest("invalid scope resource")
	}
	values, err := normalizeScopeValues(req.Values)
	if err != nil {
		return apperror.BadRequest(err.Error())
	}
	if len(values) == 0 {
		return apperror.BadRequest("at least one scope value is required")
	}
	if err := s.repo.ReplaceRoleScopes(ctx, roleID, resource, values); err != nil {
		if errors.Is(err, ErrRoleNotFound) {
			return apperror.NotFound("role not found")
		}
		return apperror.Internal("replace role scopes failed")
	}
	return nil
}

func (s *Service) ReplaceUserRoles(ctx context.Context, userID uint, roleIDs []uint) error {
	if userID == 0 {
		return apperror.BadRequest("invalid user id")
	}
	exists, err := s.repo.UserExists(ctx, userID)
	if err != nil {
		return apperror.Internal("validate user failed")
	}
	if !exists {
		return apperror.NotFound("user not found")
	}
	roleIDs, err = normalizeRequestIDs(roleIDs)
	if err != nil {
		return apperror.BadRequest(err.Error())
	}
	missing, err := s.repo.MissingRoleIDs(ctx, roleIDs)
	if err != nil {
		return apperror.Internal("validate roles failed")
	}
	if len(missing) > 0 {
		return apperror.BadRequest(fmt.Sprintf("unknown role_ids: %v", missing))
	}
	if err := s.repo.ReplaceUserRoles(ctx, userID, roleIDs); err != nil {
		return apperror.Internal("replace user roles failed")
	}
	return nil
}

func (s *Service) Seed(ctx context.Context) error {
	permissions := DefaultPermissions()
	roles := []Role{{Code: "admin", Name: "平台管理员", Description: "拥有全部已注册权限"}, {Code: "viewer", Name: "只读用户", Description: "默认只读角色"}}
	if err := s.repo.Seed(ctx, permissions, roles); err != nil {
		return err
	}
	return s.repo.BootstrapFirstAdmin(ctx)
}

func normalizeScopeValues(values []string) ([]string, error) {
	seen := make(map[string]struct{}, len(values))
	items := make([]string, 0, len(values))
	hasWildcard := false
	for _, value := range values {
		value = strings.TrimSpace(strings.ToLower(value))
		if value == "" {
			return nil, fmt.Errorf("scope values must not contain empty items")
		}
		if value == "*" {
			hasWildcard = true
			continue
		}
		if !scopeValuePattern.MatchString(value) {
			return nil, fmt.Errorf("invalid scope value %q", value)
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		items = append(items, value)
	}
	if hasWildcard {
		if len(items) > 0 {
			return nil, fmt.Errorf("wildcard scope must be the only value")
		}
		return []string{"*"}, nil
	}
	sort.Strings(items)
	return items, nil
}

func normalizeRequestIDs(values []uint) ([]uint, error) {
	if len(values) > maxBindingIDs {
		return nil, fmt.Errorf("at most %d ids are allowed", maxBindingIDs)
	}
	seen := make(map[uint]struct{}, len(values))
	items := make([]uint, 0, len(values))
	for _, value := range values {
		if value == 0 {
			return nil, fmt.Errorf("ids must be positive integers")
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		items = append(items, value)
	}
	return items, nil
}
