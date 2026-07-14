package release

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"vblog-stage1-book-api/internal/pipeline"
	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/rbac"
)

var (
	dnsLabelPattern  = regexp.MustCompile(`^[a-z0-9](?:[-a-z0-9]*[a-z0-9])?$`)
	gitCommitPattern = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)
	immutableImage   = regexp.MustCompile(`^[^\s@]+@sha256:[0-9a-fA-F]{64}$`)
)

type CreateRequest struct {
	ApplicationID uint   `json:"application_id" binding:"required"`
	Environment   string `json:"environment" binding:"required,max=32"`
	Namespace     string `json:"namespace" binding:"required,max=63"`
	Deployment    string `json:"deployment" binding:"required,max=253"`
	Container     string `json:"container" binding:"required,max=63"`
	GitCommit     string `json:"git_commit" binding:"required,max=64"`
	Image         string `json:"image" binding:"required,max=512"`
}

type DecisionRequest struct {
	Decision string `json:"decision" binding:"required,oneof=approve reject"`
	Comment  string `json:"comment" binding:"max=512"`
}

type Authorizer interface {
	Decide(context.Context, uint, string, string) (rbac.DecisionResponse, error)
}

type Service struct {
	repo       Repository
	runs       pipeline.RunClient
	authorizer Authorizer
	log        *slog.Logger
}

func NewService(
	repo Repository,
	runs pipeline.RunClient,
	authorizer Authorizer,
	logger *slog.Logger,
) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{repo: repo, runs: runs, authorizer: authorizer, log: logger}
}

func (s *Service) Create(
	ctx context.Context,
	applicantID uint,
	input CreateRequest,
) (Release, error) {
	normalizeCreateRequest(&input)
	if err := validateCreateRequest(input); err != nil {
		return Release{}, apperror.BadRequest(err.Error())
	}
	if err := s.authorizeEnvironment(
		ctx, applicantID, rbac.PermissionReleaseApply, input.Environment,
	); err != nil {
		return Release{}, err
	}
	item := Release{
		ApplicationID: input.ApplicationID, Environment: input.Environment,
		Namespace: input.Namespace, Deployment: input.Deployment, Container: input.Container,
		GitCommit: input.GitCommit, Image: input.Image,
		ApplicantID: applicantID, Status: StatusPendingApproval,
	}
	if err := s.repo.Create(ctx, &item); err != nil {
		return Release{}, apperror.Internal("create release failed")
	}
	return item, nil
}

func (s *Service) List(
	ctx context.Context,
	userID uint,
	status string,
	page int,
	size int,
) (Page, error) {
	decision, err := s.authorizer.Decide(ctx, userID, rbac.PermissionReleaseRead, "environment")
	if err != nil {
		return Page{}, err
	}
	if !decision.Allowed {
		return Page{}, apperror.Forbidden("release access denied")
	}
	status = strings.ToLower(strings.TrimSpace(status))
	if status != "" && !validStatus(status) {
		return Page{}, apperror.BadRequest("invalid release status")
	}
	page, size = normalizePage(page, size)
	items, total, err := s.repo.List(ctx, Filter{
		Environments: decision.Scope, Status: status, Page: page, Size: size,
	})
	if err != nil {
		return Page{}, apperror.Internal("list releases failed")
	}
	return Page{Items: items, Total: total, Page: page, PageSize: size}, nil
}

func (s *Service) GetDetail(
	ctx context.Context,
	userID uint,
	requestID string,
	id uint,
) (Detail, error) {
	item, err := s.loadAuthorized(ctx, userID, rbac.PermissionReleaseRead, id)
	if err != nil {
		return Detail{}, err
	}
	return s.detail(ctx, pipeline.Identity{UserID: userID, RequestID: requestID}, item)
}

func (s *Service) Decide(
	ctx context.Context,
	approverID uint,
	requestID string,
	releaseID uint,
	input DecisionRequest,
) (Detail, error) {
	input.Decision = strings.ToLower(strings.TrimSpace(input.Decision))
	input.Comment = strings.TrimSpace(input.Comment)
	if (input.Decision != "approve" && input.Decision != "reject") || utf8.RuneCountInString(input.Comment) > 512 {
		return Detail{}, apperror.BadRequest("invalid release decision")
	}
	item, err := s.repo.Get(ctx, releaseID)
	if errors.Is(err, ErrNotFound) {
		return Detail{}, apperror.NotFound("release not found")
	}
	if err != nil {
		return Detail{}, apperror.Internal("load release failed")
	}
	if err := s.authorizeEnvironment(
		ctx, approverID, rbac.PermissionReleaseApprove, item.Environment,
	); err != nil {
		return Detail{}, err
	}
	if item.ApplicantID == approverID {
		return Detail{}, apperror.Forbidden("applicant cannot approve own release")
	}

	switch item.Status {
	case StatusPendingApproval:
		next := StatusApproved
		if input.Decision == "reject" {
			next = StatusRejected
		}
		approval := Approval{
			ReleaseID: item.ID, ApproverID: approverID,
			Decision: input.Decision, Comment: input.Comment,
		}
		if err := s.repo.Decide(ctx, item, approval, next); err != nil {
			if errors.Is(err, ErrConflict) {
				return Detail{}, apperror.Conflict("release state changed; refresh and retry")
			}
			return Detail{}, apperror.Internal("save release decision failed")
		}
		item.Status = next
		if next == StatusRejected {
			return s.detail(ctx, pipeline.Identity{}, item)
		}
	case StatusApproved:
		if input.Decision != "approve" {
			return Detail{}, apperror.Conflict("approved release can only retry dispatch")
		}
	case StatusSubmitted:
		if input.Decision != "approve" {
			return Detail{}, apperror.Conflict("submitted release decision is final")
		}
		return s.detail(ctx, pipeline.Identity{UserID: approverID, RequestID: requestID}, item)
	default:
		return Detail{}, apperror.Conflict("release decision is final")
	}

	identity := pipeline.Identity{UserID: approverID, RequestID: requestID}
	run, err := s.runs.StartReleaseRun(ctx, identity, pipeline.StartReleaseRunInput{
		ExternalKey: fmt.Sprintf("vblog-release:%d", item.ID),
		Environment: item.Environment, Namespace: item.Namespace,
		Deployment: item.Deployment, Container: item.Container, Image: item.Image,
	})
	if err != nil {
		// 本地审批已经提交；结果未知时保持 approved，下一次 approve 用同一 key 重放。
		return Detail{}, s.mapPipelineError("start_release_run", item.ID, err)
	}
	if err := s.repo.BindRun(ctx, item.ID, run.ID); err != nil {
		if !errors.Is(err, ErrConflict) {
			return Detail{}, apperror.Internal("bind pipeline run failed")
		}
		current, getErr := s.repo.Get(ctx, item.ID)
		if getErr != nil || current.PipelineRunID == nil || *current.PipelineRunID != run.ID {
			return Detail{}, apperror.Conflict("release state changed; refresh and retry")
		}
		item = current
	} else {
		item.Status = StatusSubmitted
		item.PipelineRunID = &run.ID
	}
	approval, err := s.repo.GetApproval(ctx, item.ID)
	if err != nil {
		return Detail{}, apperror.Internal("load release approval failed")
	}
	return Detail{Release: item, Approval: approval, Run: &run}, nil
}

func (s *Service) detail(ctx context.Context, identity pipeline.Identity, item Release) (Detail, error) {
	approval, err := s.repo.GetApproval(ctx, item.ID)
	if err != nil {
		return Detail{}, apperror.Internal("load release approval failed")
	}
	detail := Detail{Release: item, Approval: approval}
	if item.PipelineRunID == nil {
		return detail, nil
	}
	run, err := s.runs.GetPipelineRun(ctx, identity, *item.PipelineRunID)
	if err != nil {
		return Detail{}, s.mapPipelineError("get_pipeline_run", item.ID, err)
	}
	detail.Run = &run
	return detail, nil
}

func (s *Service) loadAuthorized(
	ctx context.Context,
	userID uint,
	permission string,
	id uint,
) (Release, error) {
	item, err := s.repo.Get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return Release{}, apperror.NotFound("release not found")
	}
	if err != nil {
		return Release{}, apperror.Internal("load release failed")
	}
	decision, err := s.authorizer.Decide(ctx, userID, permission, "environment")
	if err != nil {
		return Release{}, err
	}
	if !decision.Allowed || !scopeAllows(decision.Scope, item.Environment) {
		return Release{}, apperror.NotFound("release not found")
	}
	return item, nil
}

func (s *Service) authorizeEnvironment(
	ctx context.Context,
	userID uint,
	permission string,
	environment string,
) error {
	decision, err := s.authorizer.Decide(ctx, userID, permission, "environment")
	if err != nil {
		return err
	}
	if !decision.Allowed || !scopeAllows(decision.Scope, environment) {
		return apperror.Forbidden("release environment is outside your scope")
	}
	return nil
}

func (s *Service) mapPipelineError(operation string, releaseID uint, err error) error {
	attributes := []any{"operation", operation, "release_id", releaseID, "error", err}
	var remote *pipeline.RemoteError
	if errors.As(err, &remote) {
		attributes = append(attributes,
			"pipeline_status", remote.Status,
			"pipeline_code", remote.Code,
			"pipeline_request_id", remote.RequestID,
		)
	}
	s.log.Warn("pipeline release request failed", attributes...)

	if errors.Is(err, context.Canceled) {
		return apperror.New(499, 49900, "request canceled")
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, pipeline.ErrTimeout) {
		return apperror.New(http.StatusGatewayTimeout, 50400, "pipeline request timed out; execution result may be unknown")
	}
	if errors.Is(err, pipeline.ErrUnavailable) || errors.Is(err, pipeline.ErrBadResponse) {
		return apperror.New(http.StatusBadGateway, 50200, "pipeline service unavailable")
	}
	if errors.As(err, &remote) {
		return apperror.New(http.StatusBadGateway, 50200, "pipeline release contract failed")
	}
	return apperror.Internal("pipeline request failed")
}

func normalizeCreateRequest(input *CreateRequest) {
	input.Environment = strings.ToLower(strings.TrimSpace(input.Environment))
	input.Namespace = strings.ToLower(strings.TrimSpace(input.Namespace))
	input.Deployment = strings.ToLower(strings.TrimSpace(input.Deployment))
	input.Container = strings.ToLower(strings.TrimSpace(input.Container))
	input.GitCommit = strings.TrimSpace(input.GitCommit)
	input.Image = strings.TrimSpace(input.Image)
}

func validateCreateRequest(input CreateRequest) error {
	if input.ApplicationID == 0 || !validDNSLabel(input.Environment, 32) ||
		!validDNSLabel(input.Namespace, 63) || !validDNSSubdomain(input.Deployment) ||
		!validDNSLabel(input.Container, 63) || !gitCommitPattern.MatchString(input.GitCommit) ||
		!immutableImage.MatchString(input.Image) || len(input.Image) > 512 {
		return errors.New("invalid release payload or immutable image reference")
	}
	return nil
}

func validDNSLabel(value string, maximum int) bool {
	return value != "" && len(value) <= maximum && dnsLabelPattern.MatchString(value)
}

func validDNSSubdomain(value string) bool {
	if value == "" || len(value) > 253 {
		return false
	}
	for _, label := range strings.Split(value, ".") {
		if !validDNSLabel(label, 63) {
			return false
		}
	}
	return true
}

func validStatus(status string) bool {
	switch status {
	case StatusPendingApproval, StatusApproved, StatusSubmitted, StatusRejected:
		return true
	default:
		return false
	}
}

func normalizePage(page int, size int) (int, int) {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	return page, size
}

func scopeAllows(scope []string, environment string) bool {
	for _, value := range scope {
		if value == "*" || value == environment {
			return true
		}
	}
	return false
}
