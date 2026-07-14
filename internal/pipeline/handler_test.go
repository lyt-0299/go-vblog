package pipeline

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/middleware"
	"vblog-stage1-book-api/internal/rbac"
	"vblog-stage1-book-api/internal/user"
)

type fakeJobClient struct {
	identity Identity
	input    SubmitJobInput
	listCall bool
	err      error
}

func (f *fakeJobClient) SubmitJob(_ context.Context, identity Identity, input SubmitJobInput) (Job, error) {
	f.identity, f.input = identity, input
	return Job{ID: 42, Kind: input.Kind, NodeID: input.NodeID, Status: StatusQueued}, f.err
}
func (f *fakeJobClient) GetJob(_ context.Context, identity Identity, id uint) (Job, error) {
	f.identity = identity
	return Job{ID: id, Status: StatusSucceeded, Result: json.RawMessage(`{"ok":true}`)}, f.err
}
func (f *fakeJobClient) ListJobs(_ context.Context, identity Identity, _ ListJobsQuery) (JobPage, error) {
	f.identity, f.listCall = identity, true
	return JobPage{Items: []Job{}, Page: 1, PageSize: 20}, f.err
}

type allowPermissions struct{}

func (allowPermissions) HasPermission(context.Context, uint, string) (bool, error) { return true, nil }

func TestHandlerUsesAuthenticatedIdentityInsteadOfBrowserHeader(t *testing.T) {
	client := &fakeJobClient{}
	router := pipelineTestRouter(client)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/jobs", strings.NewReader(
		`{"kind":"node.snapshot","node_id":3}`,
	))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Request-ID", "vblog-request-1")
	request.Header.Set("X-User-ID", "999")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if client.identity.UserID != 7 || client.identity.RequestID != "vblog-request-1" {
		t.Fatalf("identity=%#v", client.identity)
	}
}

func TestHandlerRejectsMalformedPaginationBeforeCallingPipeline(t *testing.T) {
	client := &fakeJobClient{}
	router := pipelineTestRouter(client)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/jobs?page=abc", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || client.listCall {
		t.Fatalf("status=%d called=%v body=%s", response.Code, client.listCall, response.Body.String())
	}
}

func TestHandlerMapsPipelineNotFoundWithoutLeakingRemoteDetails(t *testing.T) {
	client := &fakeJobClient{err: &RemoteError{
		Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "internal row 9", RequestID: "pipeline-9",
	}}
	router := pipelineTestRouter(client)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/jobs/9", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound || strings.Contains(response.Body.String(), "internal row") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestHandlerTreatsDownstreamForbiddenAsContractFailure(t *testing.T) {
	client := &fakeJobClient{err: &RemoteError{
		Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "scope drift", RequestID: "pipeline-auth-1",
	}}
	router := pipelineTestRouter(client)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/jobs", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadGateway || strings.Contains(response.Body.String(), "scope drift") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestHandlerMarksCanceledPipelineCallAsNonSuccess(t *testing.T) {
	client := &fakeJobClient{err: context.Canceled}
	router := pipelineTestRouter(client)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/jobs/9", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != statusClientClosedRequest {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestHandlerRejectsOversizedSubmitBody(t *testing.T) {
	client := &fakeJobClient{}
	router := pipelineTestRouter(client)
	body := `{"kind":"node.snapshot","node_id":3,"padding":"` + strings.Repeat("x", int(maxSubmitJobBodyBytes)) + `"}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/jobs", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusRequestEntityTooLarge || client.input.Kind != "" {
		t.Fatalf("status=%d client input=%#v body=%s", response.Code, client.input, response.Body.String())
	}
}

func pipelineTestRouter(client JobClient) http.Handler {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine := gin.New()
	engine.Use(middleware.RequestID(), middleware.ErrorHandler(logger))
	authRequired := func(c *gin.Context) {
		auth.SetIdentity(c, auth.Identity{User: user.UserResponse{ID: 7}})
		c.Next()
	}
	handler := NewHandler(client, authRequired, allowPermissions{}, logger)
	handler.RegisterRoutes(engine.Group("/api/v1"))
	return engine
}

var _ rbac.PermissionChecker = allowPermissions{}
