package release

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"vblog-stage1-book-api/internal/job"
	"vblog-stage1-book-api/internal/pkg/apperror"
)

type CreateRequest struct {
	ApplicationID uint   `json:"application_id" binding:"required"`
	Environment   string `json:"environment" binding:"required"`
	ClusterID     uint   `json:"cluster_id" binding:"required"`
	Namespace     string `json:"namespace" binding:"required"`
	Deployment    string `json:"deployment" binding:"required"`
	Container     string `json:"container" binding:"required"`
	GitCommit     string `json:"git_commit" binding:"required"`
	Image         string `json:"image" binding:"required"`
	ImageDigest   string `json:"image_digest" binding:"required"`
}
type ApprovalRequest struct {
	Decision string `json:"decision" binding:"required,oneof=approve reject"`
	Comment  string `json:"comment" binding:"max=512"`
}
type JobSubmitter interface {
	SubmitByCode(context.Context, uint, string, string, json.RawMessage) (job.Run, bool, error)
}
type Service struct {
	repo Repository
	jobs JobSubmitter
}

func NewService(repo Repository, jobs JobSubmitter) *Service { return &Service{repo: repo, jobs: jobs} }
func (s *Service) Create(ctx context.Context, applicant uint, req CreateRequest) (Release, error) {
	if !strings.Contains(req.ImageDigest, "sha256:") {
		return Release{}, apperror.BadRequest("immutable image digest is required")
	}
	item := Release{ApplicationID: req.ApplicationID, Environment: req.Environment, ClusterID: req.ClusterID, Namespace: req.Namespace, Deployment: req.Deployment, Container: req.Container, GitCommit: req.GitCommit, Image: req.Image, ImageDigest: req.ImageDigest, ApplicantID: applicant, Status: StatusPendingApproval}
	if err := s.repo.Create(ctx, &item); err != nil {
		return Release{}, apperror.Internal("create release failed")
	}
	return item, nil
}
func (s *Service) Approve(ctx context.Context, releaseID, approver uint, req ApprovalRequest) (Release, error) {
	item, err := s.repo.Get(ctx, releaseID)
	if err != nil {
		return Release{}, apperror.NotFound("release not found")
	}
	if item.ApplicantID == approver {
		return Release{}, apperror.Forbidden("applicant cannot approve own release")
	}
	next := StatusApproved
	if req.Decision == "reject" {
		next = StatusRejected
	}
	if err := ValidateTransition(item.Status, next); err != nil {
		return Release{}, apperror.Conflict(err.Error())
	}
	approval := Approval{ReleaseID: item.ID, ApproverID: approver, Decision: req.Decision, Comment: req.Comment}
	if err := s.repo.Approve(ctx, item, approval, next); err != nil {
		return Release{}, apperror.Conflict("release state changed")
	}
	item.Status = next
	if next == StatusRejected {
		return item, nil
	}
	params, _ := json.Marshal(map[string]any{"release_id": item.ID, "cluster_id": item.ClusterID, "namespace": item.Namespace, "deployment": item.Deployment, "container": item.Container, "image": item.Image + "@" + item.ImageDigest})
	run, _, err := s.jobs.SubmitByCode(ctx, approver, fmt.Sprintf("release:%d", item.ID), "release_pipeline", params)
	if err != nil {
		return Release{}, err
	}
	if err := s.repo.BindJob(ctx, item.ID, StatusApproved, run.ID); err != nil {
		if errors.Is(err, ErrReleaseConflict) {
			return Release{}, apperror.Conflict("release state changed")
		}
		return Release{}, apperror.Internal("bind release job failed")
	}
	item.Status = StatusDeploying
	item.JobRunID = run.ID
	return item, nil
}
