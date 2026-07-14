package release

import (
	"context"
	"net/http"
	"testing"

	"vblog-stage1-book-api/internal/pipeline"
	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/rbac"
)

type fakeAuthorizer struct {
	allowed bool
	scope   []string
	err     error
}

func (f fakeAuthorizer) Decide(context.Context, uint, string, string) (rbac.DecisionResponse, error) {
	return rbac.DecisionResponse{Allowed: f.allowed, Scope: f.scope}, f.err
}

type fakeRunClient struct {
	startResults []pipeline.Run
	startErrors  []error
	startInputs  []pipeline.StartReleaseRunInput
	getRun       pipeline.Run
	getErr       error
	getCalls     int
}

type conflictBindRepository struct{ Repository }

func (conflictBindRepository) BindRun(context.Context, uint, uint) error { return ErrConflict }

func (f *fakeRunClient) StartReleaseRun(
	_ context.Context,
	_ pipeline.Identity,
	input pipeline.StartReleaseRunInput,
) (pipeline.Run, error) {
	f.startInputs = append(f.startInputs, input)
	index := len(f.startInputs) - 1
	if index < len(f.startErrors) && f.startErrors[index] != nil {
		return pipeline.Run{}, f.startErrors[index]
	}
	if index < len(f.startResults) {
		return f.startResults[index], nil
	}
	return pipeline.Run{}, nil
}

func (f *fakeRunClient) GetPipelineRun(context.Context, pipeline.Identity, uint) (pipeline.Run, error) {
	f.getCalls++
	return f.getRun, f.getErr
}

func TestServiceRejectsMutableImageBeforeWriting(t *testing.T) {
	db := openReleaseTestDB(t)
	service := NewService(NewGormRepository(db), &fakeRunClient{}, fakeAuthorizer{
		allowed: true, scope: []string{"prod"},
	}, nil)
	_, err := service.Create(context.Background(), 1, CreateRequest{
		ApplicationID: 1, Environment: "prod", Namespace: "vblog",
		Deployment: "api", Container: "app", GitCommit: "abcdef1",
		Image: "registry.example.com/vblog:latest",
	})
	assertHTTPStatus(t, err, http.StatusBadRequest)
	var count int64
	if err := db.Model(&Release{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("invalid request wrote releases: count = %d, error = %v", count, err)
	}
}

func TestServiceForbidsSelfApproval(t *testing.T) {
	db := openReleaseTestDB(t)
	repo := NewGormRepository(db)
	item := testRelease(7, "prod")
	if err := repo.Create(context.Background(), &item); err != nil {
		t.Fatal(err)
	}
	runs := &fakeRunClient{}
	service := NewService(repo, runs, fakeAuthorizer{allowed: true, scope: []string{"prod"}}, nil)
	_, err := service.Decide(context.Background(), 7, "request-1", item.ID, DecisionRequest{Decision: "approve"})
	assertHTTPStatus(t, err, http.StatusForbidden)
	if len(runs.startInputs) != 0 {
		t.Fatalf("self approval dispatched %d pipeline runs", len(runs.startInputs))
	}
}

func TestServiceRetriesUnknownDispatchWithSameExternalKey(t *testing.T) {
	db := openReleaseTestDB(t)
	repo := NewGormRepository(db)
	item := testRelease(1, "prod")
	if err := repo.Create(context.Background(), &item); err != nil {
		t.Fatal(err)
	}
	runs := &fakeRunClient{
		startErrors:  []error{pipeline.ErrTimeout, nil},
		startResults: []pipeline.Run{{}, {ID: 42, ExternalKey: "vblog-release:1", Status: pipeline.StatusQueued}},
	}
	service := NewService(repo, runs, fakeAuthorizer{allowed: true, scope: []string{"prod"}}, nil)

	_, err := service.Decide(context.Background(), 2, "request-1", item.ID, DecisionRequest{Decision: "approve"})
	assertHTTPStatus(t, err, http.StatusGatewayTimeout)
	approved, err := repo.Get(context.Background(), item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if approved.Status != StatusApproved || approved.PipelineRunID != nil {
		t.Fatalf("unknown outcome must remain retryable: %#v", approved)
	}

	detail, err := service.Decide(context.Background(), 2, "request-2", item.ID, DecisionRequest{Decision: "approve"})
	if err != nil {
		t.Fatal(err)
	}
	if detail.Release.Status != StatusSubmitted || detail.Release.PipelineRunID == nil || *detail.Release.PipelineRunID != 42 {
		t.Fatalf("detail = %#v", detail)
	}
	if len(runs.startInputs) != 2 || runs.startInputs[0].ExternalKey != runs.startInputs[1].ExternalKey ||
		runs.startInputs[0].ExternalKey != "vblog-release:1" {
		t.Fatalf("external keys = %#v", runs.startInputs)
	}
	var approvalCount int64
	if err := db.Model(&Approval{}).Count(&approvalCount).Error; err != nil || approvalCount != 1 {
		t.Fatalf("approval count = %d, error = %v", approvalCount, err)
	}
}

func TestServiceRejectIsTerminalAndDoesNotDispatch(t *testing.T) {
	db := openReleaseTestDB(t)
	repo := NewGormRepository(db)
	item := testRelease(1, "prod")
	if err := repo.Create(context.Background(), &item); err != nil {
		t.Fatal(err)
	}
	runs := &fakeRunClient{}
	service := NewService(repo, runs, fakeAuthorizer{allowed: true, scope: []string{"prod"}}, nil)
	detail, err := service.Decide(context.Background(), 2, "request-1", item.ID, DecisionRequest{
		Decision: "reject", Comment: "risk is too high",
	})
	if err != nil {
		t.Fatal(err)
	}
	if detail.Release.Status != StatusRejected || detail.Approval == nil ||
		detail.Approval.Decision != "reject" || detail.Run != nil || len(runs.startInputs) != 0 {
		t.Fatalf("detail = %#v, starts = %d", detail, len(runs.startInputs))
	}
	_, err = service.Decide(context.Background(), 2, "request-2", item.ID, DecisionRequest{Decision: "approve"})
	assertHTTPStatus(t, err, http.StatusConflict)
}

func TestServiceSubmittedReplayOnlyReadsExistingRun(t *testing.T) {
	db := openReleaseTestDB(t)
	repo := NewGormRepository(db)
	item := testRelease(1, "prod")
	if err := repo.Create(context.Background(), &item); err != nil {
		t.Fatal(err)
	}
	if err := repo.Decide(context.Background(), item, Approval{
		ReleaseID: item.ID, ApproverID: 2, Decision: "approve",
	}, StatusApproved); err != nil {
		t.Fatal(err)
	}
	if err := repo.BindRun(context.Background(), item.ID, 42); err != nil {
		t.Fatal(err)
	}
	runs := &fakeRunClient{getRun: pipeline.Run{ID: 42, Status: pipeline.StatusSucceeded}}
	service := NewService(repo, runs, fakeAuthorizer{allowed: true, scope: []string{"prod"}}, nil)
	detail, err := service.Decide(context.Background(), 2, "request-2", item.ID, DecisionRequest{Decision: "approve"})
	if err != nil {
		t.Fatal(err)
	}
	if detail.Run == nil || detail.Run.ID != 42 || runs.getCalls != 1 || len(runs.startInputs) != 0 {
		t.Fatalf("detail = %#v, get calls = %d, starts = %d", detail, runs.getCalls, len(runs.startInputs))
	}
}

func TestServiceDoesNotHideRunBindingConflict(t *testing.T) {
	db := openReleaseTestDB(t)
	base := NewGormRepository(db)
	item := testRelease(1, "prod")
	if err := base.Create(context.Background(), &item); err != nil {
		t.Fatal(err)
	}
	if err := base.Decide(context.Background(), item, Approval{
		ReleaseID: item.ID, ApproverID: 2, Decision: "approve",
	}, StatusApproved); err != nil {
		t.Fatal(err)
	}
	runs := &fakeRunClient{startResults: []pipeline.Run{{ID: 42, Status: pipeline.StatusQueued}}}
	service := NewService(conflictBindRepository{Repository: base}, runs,
		fakeAuthorizer{allowed: true, scope: []string{"prod"}}, nil)
	_, err := service.Decide(context.Background(), 2, "request-2", item.ID, DecisionRequest{Decision: "approve"})
	assertHTTPStatus(t, err, http.StatusConflict)
}

func TestServiceHidesOutOfScopeReleaseAsNotFound(t *testing.T) {
	db := openReleaseTestDB(t)
	repo := NewGormRepository(db)
	item := testRelease(1, "prod")
	if err := repo.Create(context.Background(), &item); err != nil {
		t.Fatal(err)
	}
	service := NewService(repo, &fakeRunClient{}, fakeAuthorizer{allowed: true, scope: []string{"test"}}, nil)
	_, err := service.GetDetail(context.Background(), 3, "request-1", item.ID)
	assertHTTPStatus(t, err, http.StatusNotFound)
}

func assertHTTPStatus(t *testing.T, err error, want int) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want HTTP %d", want)
	}
	appErr, ok := apperror.From(err)
	if !ok {
		t.Fatalf("error = %v, want application error with HTTP %d", err, want)
	}
	if appErr.HTTPStatus != want {
		t.Fatalf("error = %v, HTTP status = %d, want %d", err, appErr.HTTPStatus, want)
	}
}

var (
	_ Authorizer         = fakeAuthorizer{}
	_ pipeline.RunClient = (*fakeRunClient)(nil)
)
