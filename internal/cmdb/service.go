package cmdb

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"vblog-stage1-book-api/internal/pkg/apperror"
)

type CreateHostRequest struct {
	Hostname    string `json:"hostname" binding:"required,max=128"`
	PrivateIP   string `json:"private_ip" binding:"max=64"`
	PublicIP    string `json:"public_ip" binding:"max=64"`
	OS          string `json:"os" binding:"max=128"`
	Environment string `json:"environment" binding:"required,max=32"`
	OwnerID     uint   `json:"owner_id"`
}

type UpdateHostRequest struct {
	Hostname  *string `json:"hostname" binding:"omitempty,max=128"`
	PrivateIP *string `json:"private_ip" binding:"omitempty,max=64"`
	PublicIP  *string `json:"public_ip" binding:"omitempty,max=64"`
	OS        *string `json:"os" binding:"omitempty,max=128"`
	OwnerID   *uint   `json:"owner_id"`
	Status    *string `json:"status"`
	Version   uint    `json:"version" binding:"required"`
}

type HostListResponse struct {
	Items    []Host `json:"items"`
	Total    int64  `json:"total"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
}

type Service struct {
	repo Repository
	log  *slog.Logger
}

func NewService(repo Repository, log *slog.Logger) *Service { return &Service{repo: repo, log: log} }

func (s *Service) CreateHost(ctx context.Context, req CreateHostRequest, scope []string) (Host, error) {
	hostname := strings.ToLower(strings.TrimSpace(req.Hostname))
	item := Host{Provider: "manual", ExternalID: hostname, Hostname: hostname, PrivateIP: strings.TrimSpace(req.PrivateIP), PublicIP: strings.TrimSpace(req.PublicIP), OS: strings.TrimSpace(req.OS), Environment: strings.ToLower(strings.TrimSpace(req.Environment)), OwnerID: req.OwnerID, Status: HostStatusActive}
	if item.Hostname == "" {
		return Host{}, apperror.BadRequest("hostname is required")
	}
	if item.Environment == "" {
		return Host{}, apperror.BadRequest("environment is required")
	}
	if !scopeAllows(scope, item.Environment) {
		return Host{}, apperror.Forbidden("environment is outside data scope")
	}
	if err := s.repo.CreateHost(ctx, &item); err != nil {
		return Host{}, apperror.Internal("create host failed")
	}
	return item, nil
}

func (s *Service) ListHosts(ctx context.Context, keyword, status string, page, size int, scope []string) (HostListResponse, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	items, total, err := s.repo.ListHosts(ctx, HostFilter{Keyword: strings.TrimSpace(keyword), Status: status, Environments: scope, Page: page, Size: size})
	if err != nil {
		return HostListResponse{}, apperror.Internal("list hosts failed")
	}
	return HostListResponse{Items: items, Total: total, Page: page, PageSize: size}, nil
}

func (s *Service) UpdateHost(ctx context.Context, id, operatorID uint, requestID string, req UpdateHostRequest, scope []string) (Host, error) {
	old, err := s.repo.GetHost(ctx, id)
	if errors.Is(err, ErrHostNotFound) {
		return Host{}, apperror.NotFound("host not found")
	}
	if err != nil {
		return Host{}, apperror.Internal("load host failed")
	}
	// 更新和读取使用同一数据边界。无范围时返回 404，减少调用者枚举其他环境资产。
	if !scopeAllows(scope, old.Environment) {
		return Host{}, apperror.NotFound("host not found")
	}
	fields := map[string]any{}
	changes := []AssetChange{}
	add := func(name, oldValue, newValue string) {
		if oldValue != newValue {
			fields[name] = newValue
			changes = append(changes, NewChange(id, operatorID, requestID, name, oldValue, newValue))
		}
	}
	if req.Hostname != nil {
		add("hostname", old.Hostname, strings.TrimSpace(*req.Hostname))
	}
	if req.PrivateIP != nil {
		add("private_ip", old.PrivateIP, strings.TrimSpace(*req.PrivateIP))
	}
	if req.PublicIP != nil {
		add("public_ip", old.PublicIP, strings.TrimSpace(*req.PublicIP))
	}
	if req.OS != nil {
		add("os", old.OS, strings.TrimSpace(*req.OS))
	}
	if req.OwnerID != nil && *req.OwnerID != old.OwnerID {
		fields["owner_id"] = *req.OwnerID
		changes = append(changes, NewChange(id, operatorID, requestID, "owner_id", formatUint(old.OwnerID), formatUint(*req.OwnerID)))
	}
	if req.Status != nil {
		add("status", old.Status, *req.Status)
	}
	if len(fields) == 0 {
		return old, nil
	}
	item, err := s.repo.UpdateHost(ctx, old, req.Version, fields, changes)
	if errors.Is(err, ErrHostConflict) {
		return Host{}, apperror.Conflict("host was updated by another request")
	}
	if err != nil {
		return Host{}, apperror.Internal("update host failed")
	}
	return item, nil
}

func scopeAllows(scope []string, environment string) bool {
	for _, value := range scope {
		if value == "*" || value == environment {
			return true
		}
	}
	return false
}

type SyncService struct {
	repo     Repository
	maxPages int
}

func NewSyncService(repo Repository) *SyncService { return &SyncService{repo: repo, maxPages: 1000} }

func (s *SyncService) Sync(ctx context.Context, provider Provider, account, region string) (SyncRun, error) {
	run := SyncRun{Provider: provider.Name(), Account: account, Region: region, Status: "running", StartedAt: time.Now().UTC()}
	if err := s.repo.CreateSyncRun(ctx, &run); err != nil {
		return SyncRun{}, err
	}
	finish := func(status string, syncErr error) (SyncRun, error) {
		now := time.Now().UTC()
		run.Status = status
		run.FinishedAt = &now
		if syncErr != nil {
			run.Error = syncErr.Error()
		}
		if err := s.repo.FinishSyncRun(context.WithoutCancel(ctx), &run); err != nil && syncErr == nil {
			syncErr = err
		}
		return run, syncErr
	}
	if err := provider.Check(ctx); err != nil {
		return finish("failed", fmt.Errorf("provider connectivity: %w", err))
	}
	token := ""
	seenTokens := map[string]struct{}{}
	for pageNo := 1; pageNo <= s.maxPages; pageNo++ {
		page, err := provider.ListHosts(ctx, PageRequest{Region: region, Token: token, Limit: 100})
		if err != nil {
			run.Failed++
			return finish("failed", fmt.Errorf("list page %d: %w", pageNo, err))
		}
		run.Pages++
		run.Discovered += len(page.Items)
		for _, item := range page.Items {
			item.Provider = provider.Name()
			item.Account = account
			item.Region = region
			created, err := s.repo.UpsertDiscoveredHost(ctx, item)
			if err != nil {
				run.Failed++
				continue
			}
			if created {
				run.Created++
			} else {
				run.Updated++
			}
		}
		if page.NextToken == "" {
			return finish("success", nil)
		}
		if page.NextToken == token {
			return finish("failed", ErrRepeatedPageToken)
		}
		if _, ok := seenTokens[page.NextToken]; ok {
			return finish("failed", ErrRepeatedPageToken)
		}
		seenTokens[page.NextToken] = struct{}{}
		token = page.NextToken
	}
	return finish("failed", fmt.Errorf("provider exceeded max pages"))
}
