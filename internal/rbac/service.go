package rbac

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"sort"
	"strings"

	"vblog-stage1-book-api/internal/pkg/apperror"
)

var (
	codePattern     = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,31}$`)
	resourcePattern = regexp.MustCompile(`^[a-z][a-z0-9_.-]{1,63}$`)
)

type Service struct {
	repo Repository
	log  *slog.Logger
}

func NewService(repo Repository, log *slog.Logger) *Service { return &Service{repo: repo, log: log} }

func (s *Service) PermissionCodes(ctx context.Context, userID uint) ([]string, error) {
	codes, err := s.repo.PermissionCodes(ctx, userID)
	if err != nil {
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
	for _, code := range codes {
		if code == required || code == "*" {
			return true, nil
		}
	}
	return false, nil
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
		return DecisionResponse{}, apperror.Internal("load data scope failed")
	}
	// Repository 正常会 Distinct；Service 再规范化一次，使 fake/远程实现也遵守稳定响应合同。
	decision.Scope = normalizeScopeValues(values)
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
	role := Role{Code: req.Code, Name: req.Name, Description: strings.TrimSpace(req.Description)}
	if err := s.repo.CreateRole(ctx, &role, req.PermissionIDs); err != nil {
		if errors.Is(err, ErrRoleCodeDuplicated) {
			return Role{}, apperror.Conflict("role code already exists")
		}
		return Role{}, apperror.Internal("create role failed")
	}
	return role, nil
}

func (s *Service) ReplaceRolePermissions(ctx context.Context, roleID uint, permissionIDs []uint) error {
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
	values := normalizeScopeValues(req.Values)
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
	if err := s.repo.ReplaceUserRoles(ctx, userID, roleIDs); err != nil {
		return apperror.Internal("replace user roles failed")
	}
	return nil
}

func (s *Service) Seed(ctx context.Context) error {
	permissions := []Permission{
		{Code: "rbac:role:list", Name: "查看角色"}, {Code: "rbac:role:create", Name: "创建角色"},
		{Code: "rbac:role:grant", Name: "分配权限"}, {Code: "rbac:user:grant", Name: "绑定用户角色"},
		{Code: "cmdb:host:list", Name: "查看资产"}, {Code: "cmdb:host:write", Name: "维护资产"},
		{Code: "audit:event:list", Name: "查看审计"}, {Code: "job:run", Name: "执行任务"},
		{Code: "k8s:read", Name: "查看 Kubernetes"}, {Code: "k8s:write", Name: "操作 Kubernetes"},
		{Code: "release:apply", Name: "申请发布"}, {Code: "release:approve", Name: "审批发布"},
	}
	roles := []Role{{Code: "admin", Name: "平台管理员", Description: "拥有全部已注册权限"}, {Code: "viewer", Name: "只读用户", Description: "默认只读角色"}}
	if err := s.repo.Seed(ctx, permissions, roles); err != nil {
		return err
	}
	return s.repo.BootstrapFirstAdmin(ctx)
}

func normalizeScopeValues(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	items := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(strings.ToLower(value))
		if value == "" || len(value) > 128 {
			continue
		}
		if value == "*" {
			// 通配范围覆盖其他具体值，统一返回单个 "*"，让查询层判断更简单。
			return []string{"*"}
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		items = append(items, value)
	}
	sort.Strings(items)
	return items
}
