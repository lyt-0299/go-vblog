package release

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/auth"
	"vblog-stage1-book-api/internal/pipeline"
	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/requestid"
	"vblog-stage1-book-api/internal/user"
)

func TestHandlerRejectsUnknownJSONFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest(http.MethodPost, "/releases", strings.NewReader(`{
		"application_id":1,
		"environment":"prod",
		"namespace":"vblog",
		"deployment":"api",
		"container":"app",
		"git_commit":"abcdef1",
		"image":"registry/vblog@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"surprise":true
	}`))
	auth.SetIdentity(context, auth.Identity{User: user.UserResponse{ID: 1}})
	handler := NewHandler(nil, nil, nil)
	handler.Create(context)

	if len(context.Errors) != 1 {
		t.Fatalf("errors = %#v", context.Errors)
	}
	assertHTTPStatus(t, context.Errors.Last().Err, http.StatusBadRequest)
}

func TestHandlerRejectsOversizedPayload(t *testing.T) {
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest(http.MethodPost, "/releases", strings.NewReader(`{"padding":"`+
		strings.Repeat("x", int(maxReleaseBodyBytes))+`"}`))
	auth.SetIdentity(context, auth.Identity{User: user.UserResponse{ID: 1}})
	handler := NewHandler(nil, nil, nil)
	handler.Create(context)

	appErr, ok := apperror.From(context.Errors.Last().Err)
	if !ok || appErr.HTTPStatus != http.StatusRequestEntityTooLarge {
		t.Fatalf("error = %#v", context.Errors.Last().Err)
	}
}

func TestHandlerAppliesBindingRulesAfterStrictDecode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest(http.MethodPost, "/releases", strings.NewReader(`{
		"application_id":1,
		"environment":"prod"
	}`))
	auth.SetIdentity(context, auth.Identity{User: user.UserResponse{ID: 1}})
	handler := NewHandler(nil, nil, nil)
	handler.Create(context)

	if len(context.Errors) != 1 {
		t.Fatalf("errors = %#v", context.Errors)
	}
	assertHTTPStatus(t, context.Errors.Last().Err, http.StatusBadRequest)
}

func TestHandlerReturnsAcceptedOnlyAfterRunIsBound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := openReleaseTestDB(t)
	repo := NewGormRepository(db)
	item := testRelease(1, "prod")
	if err := repo.Create(context.Background(), &item); err != nil {
		t.Fatal(err)
	}
	runs := &fakeRunClient{startResults: []pipeline.Run{{
		ID: 42, ExternalKey: "vblog-release:1", Environment: "prod", Status: pipeline.StatusQueued,
	}}}
	service := NewService(repo, runs, fakeAuthorizer{allowed: true, scope: []string{"prod"}}, nil)
	handler := NewHandler(service, nil, nil)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Params = gin.Params{{Key: "id", Value: "1"}}
	context.Request = httptest.NewRequest(http.MethodPost, "/releases/1/decision", strings.NewReader(`{
		"decision":"approve",
		"comment":"reviewed"
	}`))
	context.Set(requestid.ContextKey, "request-1")
	auth.SetIdentity(context, auth.Identity{User: user.UserResponse{ID: 2}})
	handler.Decide(context)

	if len(context.Errors) != 0 || recorder.Code != http.StatusAccepted {
		t.Fatalf("status = %d, errors = %#v, body = %s", recorder.Code, context.Errors, recorder.Body.String())
	}
	stored, err := repo.Get(context.Request.Context(), item.ID)
	if err != nil || stored.PipelineRunID == nil || *stored.PipelineRunID != 42 {
		t.Fatalf("stored = %#v, error = %v", stored, err)
	}
}

func TestPositiveIntEnforcesPaginationBounds(t *testing.T) {
	if value, err := positiveInt("", 20, 100); err != nil || value != 20 {
		t.Fatalf("default = %d, error = %v", value, err)
	}
	for _, raw := range []string{"0", "-1", "101", "not-a-number"} {
		if _, err := positiveInt(raw, 20, 100); err == nil {
			t.Fatalf("positiveInt(%q) accepted invalid value", raw)
		}
	}
}
