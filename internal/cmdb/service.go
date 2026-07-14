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

type Service struct {
	repo HostRepository
	log  *slog.Logger
}

func NewService(repo HostRepository, log *slog.Logger) *Service {
	return &Service{repo: repo, log: log}
}

func (s *Service) CreateHost(ctx context.Context, req CreateHostRequest, scope []string) (HostResponse, error) {
	hostname, err := normalizeHostname(req.Hostname)
	if err != nil {
		return HostResponse{}, apperror.BadRequest(err.Error())
	}
	privateIP, err := normalizeIPAddress(req.PrivateIP)
	if err != nil {
		return HostResponse{}, apperror.BadRequest("private_ip: " + err.Error())
	}
	publicIP, err := normalizeIPAddress(req.PublicIP)
	if err != nil {
		return HostResponse{}, apperror.BadRequest("public_ip: " + err.Error())
	}
	environment, err := normalizeEnvironment(req.Environment)
	if err != nil {
		return HostResponse{}, apperror.BadRequest(err.Error())
	}
	if !scopeAllows(scope, environment) {
		return HostResponse{}, apperror.Forbidden("environment is outside data scope")
	}
	osName, err := normalizeOS(req.OS)
	if err != nil {
		return HostResponse{}, apperror.BadRequest(err.Error())
	}

	item := Host{
		Provider: "manual", ExternalID: hostname, Hostname: hostname,
		PrivateIP: privateIP, PublicIP: publicIP, OS: osName,
		Environment: environment, OwnerID: req.OwnerID,
		Status: HostStatusActive, Version: 1,
	}
	if err := s.repo.CreateHost(ctx, &item); err != nil {
		if errors.Is(err, ErrHostAlreadyExists) {
			return HostResponse{}, apperror.Conflict("host already exists")
		}
		s.logRepositoryError(ctx, "create CMDB host failed", err, "hostname", hostname)
		return HostResponse{}, apperror.Internal("create host failed")
	}
	return item.ToResponse(), nil
}

func (s *Service) ListHosts(ctx context.Context, keyword, status string, page, size int, scope []string) (Page[HostResponse], error) {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	status = strings.TrimSpace(status)
	if status != "" {
		var err error
		status, err = normalizeHostStatus(status)
		if err != nil {
			return Page[HostResponse]{}, apperror.BadRequest(err.Error())
		}
	}
	items, total, err := s.repo.ListHosts(ctx, HostFilter{
		Keyword: strings.TrimSpace(keyword), Status: status,
		Environments: append([]string(nil), scope...), Page: page, PageSize: size,
	})
	if err != nil {
		s.logRepositoryError(ctx, "list CMDB hosts failed", err, "page", page, "page_size", size)
		return Page[HostResponse]{}, apperror.Internal("list hosts failed")
	}
	responses := make([]HostResponse, 0, len(items))
	for _, item := range items {
		responses = append(responses, item.ToResponse())
	}
	return Page[HostResponse]{Items: responses, Total: total, Page: page, PageSize: size}, nil
}

func (s *Service) UpdateHost(ctx context.Context, id, operatorID uint, requestID string, req UpdateHostRequest, scope []string) (HostResponse, error) {
	if req.Version == 0 {
		return HostResponse{}, apperror.BadRequest("version must be a positive integer")
	}
	old, err := s.repo.GetHost(ctx, id)
	if errors.Is(err, ErrHostNotFound) {
		return HostResponse{}, apperror.NotFound("host not found")
	}
	if err != nil {
		s.logRepositoryError(ctx, "load CMDB host failed", err, "host_id", id)
		return HostResponse{}, apperror.Internal("load host failed")
	}
	// 更新和读取使用同一数据边界。无范围时返回 404，减少调用者枚举其他环境资产。
	if !scopeAllows(scope, old.Environment) {
		return HostResponse{}, apperror.NotFound("host not found")
	}
	if old.Version != req.Version {
		return HostResponse{}, apperror.Conflict("host was updated by another request")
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
		hostname, err := normalizeHostname(*req.Hostname)
		if err != nil {
			return HostResponse{}, apperror.BadRequest(err.Error())
		}
		add("hostname", old.Hostname, hostname)
		// A manual host uses the normalized hostname as its provider identity.
		// Keeping external_id in step preserves the composite uniqueness contract.
		if old.Provider == "manual" && old.ExternalID != hostname {
			fields["external_id"] = hostname
		}
	}
	if req.PrivateIP != nil {
		privateIP, err := normalizeIPAddress(*req.PrivateIP)
		if err != nil {
			return HostResponse{}, apperror.BadRequest("private_ip: " + err.Error())
		}
		add("private_ip", old.PrivateIP, privateIP)
	}
	if req.PublicIP != nil {
		publicIP, err := normalizeIPAddress(*req.PublicIP)
		if err != nil {
			return HostResponse{}, apperror.BadRequest("public_ip: " + err.Error())
		}
		add("public_ip", old.PublicIP, publicIP)
	}
	if req.OS != nil {
		osName, err := normalizeOS(*req.OS)
		if err != nil {
			return HostResponse{}, apperror.BadRequest(err.Error())
		}
		add("os", old.OS, osName)
	}
	if req.OwnerID != nil && *req.OwnerID != old.OwnerID {
		fields["owner_id"] = *req.OwnerID
		changes = append(changes, NewChange(id, operatorID, requestID, "owner_id", formatUint(old.OwnerID), formatUint(*req.OwnerID)))
	}
	if req.Status != nil {
		status, err := normalizeHostStatus(*req.Status)
		if err != nil {
			return HostResponse{}, apperror.BadRequest(err.Error())
		}
		add("status", old.Status, status)
	}
	if len(fields) == 0 {
		return old.ToResponse(), nil
	}
	item, err := s.repo.UpdateHost(ctx, old, req.Version, fields, changes)
	if errors.Is(err, ErrHostConflict) {
		return HostResponse{}, apperror.Conflict("host was updated by another request")
	}
	if errors.Is(err, ErrHostAlreadyExists) {
		return HostResponse{}, apperror.Conflict("host already exists")
	}
	if err != nil {
		s.logRepositoryError(ctx, "update CMDB host failed", err, "host_id", id, "version", req.Version)
		return HostResponse{}, apperror.Internal("update host failed")
	}
	return item.ToResponse(), nil
}

func (s *Service) logRepositoryError(ctx context.Context, message string, err error, attributes ...any) {
	if s.log == nil {
		return
	}
	args := make([]any, 0, len(attributes)+2)
	args = append(args, "error", err)
	args = append(args, attributes...)
	s.log.ErrorContext(ctx, message, args...)
}

func scopeAllows(scope []string, environment string) bool {
	environment = strings.ToLower(strings.TrimSpace(environment))
	for _, value := range scope {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "*" || value == environment {
			return true
		}
	}
	return false
}

type SyncService struct {
	repo     SyncRepository
	maxPages int
}

func NewSyncService(repo SyncRepository) *SyncService {
	return &SyncService{repo: repo, maxPages: 1000}
}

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
		// 原请求可以已取消，但 SyncRun 收尾不能无限阻塞；使用独立的短预算。
		finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if err := s.repo.FinishSyncRun(finishCtx, &run); err != nil {
			finishErr := fmt.Errorf("finish sync run: %w", err)
			if syncErr != nil {
				syncErr = errors.Join(syncErr, finishErr)
			} else {
				syncErr = finishErr
			}
		}
		return run, syncErr
	}
	failureStatus := func() string {
		if run.Created+run.Updated > 0 {
			return "partial"
		}
		return "failed"
	}
	if err := provider.Check(ctx); err != nil {
		return finish("failed", fmt.Errorf("provider connectivity: %w", err))
	}
	token := ""
	seenTokens := map[string]struct{}{}
	var firstPersistErr error
	for pageNo := 1; pageNo <= s.maxPages; pageNo++ {
		page, err := provider.ListHosts(ctx, PageRequest{Region: region, Token: token, Limit: 100})
		if err != nil {
			run.Failed++
			return finish(failureStatus(), fmt.Errorf("list page %d: %w", pageNo, err))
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
				if firstPersistErr == nil {
					firstPersistErr = err
				}
				continue
			}
			if created {
				run.Created++
			} else {
				run.Updated++
			}
		}
		if page.NextToken == "" {
			if run.Failed > 0 {
				return finish("partial", fmt.Errorf("persist discovered hosts: %d failed: %w", run.Failed, firstPersistErr))
			}
			return finish("success", nil)
		}
		if page.NextToken == token {
			return finish(failureStatus(), ErrRepeatedPageToken)
		}
		if _, ok := seenTokens[page.NextToken]; ok {
			return finish(failureStatus(), ErrRepeatedPageToken)
		}
		seenTokens[page.NextToken] = struct{}{}
		token = page.NextToken
	}
	return finish(failureStatus(), fmt.Errorf("provider exceeded max pages"))
}
