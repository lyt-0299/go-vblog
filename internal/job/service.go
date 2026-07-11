package job

import (
	"context"
	"encoding/json"
	"strings"
	"vblog-stage1-book-api/internal/pkg/apperror"
)

type SubmitRequest struct {
	JobID  uint            `json:"job_id" binding:"required"`
	Params json.RawMessage `json:"params" binding:"required"`
}
type Service struct{ repo Repository }

func NewService(repo Repository) *Service { return &Service{repo: repo} }
func (s *Service) Submit(ctx context.Context, operatorID uint, key string, req SubmitRequest) (Run, bool, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return Run{}, false, apperror.BadRequest("Idempotency-Key is required")
	}
	if !json.Valid(req.Params) {
		return Run{}, false, apperror.BadRequest("params must be valid JSON")
	}
	run := Run{JobID: req.JobID, OperatorID: operatorID, IdempotencyKey: key, Status: StatusPending, Params: req.Params, Result: []byte(`{}`)}
	created, err := s.repo.CreateRun(ctx, &run)
	if err != nil {
		return Run{}, false, apperror.Internal("create job run failed")
	}
	return run, created, nil
}
func (s *Service) SubmitByCode(ctx context.Context, operatorID uint, key, code string, params json.RawMessage) (Run, bool, error) {
	definition, err := s.repo.GetDefinitionByCode(ctx, code)
	if err != nil {
		return Run{}, false, apperror.NotFound("job definition not found")
	}
	return s.Submit(ctx, operatorID, key, SubmitRequest{JobID: definition.ID, Params: params})
}
func (s *Service) Get(ctx context.Context, id uint) (Run, error) {
	run, err := s.repo.GetRun(ctx, id)
	if err != nil {
		return Run{}, apperror.NotFound("job run not found")
	}
	return run, nil
}
func (s *Service) Cancel(ctx context.Context, id uint) error {
	if err := s.repo.RequestCancel(ctx, id); err != nil {
		return apperror.Internal("cancel job failed")
	}
	return nil
}
func (s *Service) Logs(ctx context.Context, id uint, after uint64) ([]Log, error) {
	items, err := s.repo.ListLogs(ctx, id, after, 200)
	if err != nil {
		return nil, apperror.Internal("list job logs failed")
	}
	return items, nil
}
