package pipeline

import (
	"context"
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

type fakeKubeClient struct {
	identity   Identity
	query      ListDeploymentsQuery
	update     UpdateDeploymentImageInput
	listCalled bool
	err        error
}

func (f *fakeKubeClient) ListDeployments(
	_ context.Context,
	identity Identity,
	query ListDeploymentsQuery,
) (DeploymentPage, error) {
	f.identity, f.query, f.listCalled = identity, query, true
	return DeploymentPage{Items: []DeploymentSummary{}, Continue: "next"}, f.err
}

func (f *fakeKubeClient) UpdateDeploymentImage(
	_ context.Context,
	identity Identity,
	input UpdateDeploymentImageInput,
) (DeploymentImageResult, error) {
	f.identity, f.update = identity, input
	return DeploymentImageResult{Namespace: input.Namespace, Name: input.Name, Changed: true}, f.err
}

type denyPermissions struct{}

func (denyPermissions) HasPermission(context.Context, uint, string) (bool, error) { return false, nil }

func TestKubeHandlerUsesAuthenticatedIdentityAndParsesQuery(t *testing.T) {
	client := &fakeKubeClient{}
	router := kubeTestRouter(client, allowPermissions{})
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/kube/namespaces/test/deployments?label_selector=app%3Dapi&limit=20&continue=opaque",
		nil,
	)
	request.Header.Set("X-Request-ID", "vblog-kube-1")
	request.Header.Set("X-User-ID", "999")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if client.identity.UserID != 7 || client.identity.RequestID != "vblog-kube-1" {
		t.Fatalf("identity=%#v", client.identity)
	}
	if client.query.Namespace != "test" || client.query.Limit != 20 || client.query.Continue != "opaque" {
		t.Fatalf("query=%#v", client.query)
	}
}

func TestKubeHandlerRejectsInvalidLimitBeforeCallingPipeline(t *testing.T) {
	client := &fakeKubeClient{}
	router := kubeTestRouter(client, allowPermissions{})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(
		http.MethodGet, "/api/v1/kube/namespaces/test/deployments?limit=all", nil,
	))
	if response.Code != http.StatusBadRequest || client.listCalled {
		t.Fatalf("status=%d called=%v body=%s", response.Code, client.listCalled, response.Body.String())
	}
}

func TestKubeHandlerEnforcesLocalPermission(t *testing.T) {
	client := &fakeKubeClient{}
	router := kubeTestRouter(client, denyPermissions{})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(
		http.MethodGet, "/api/v1/kube/namespaces/test/deployments", nil,
	))
	if response.Code != http.StatusForbidden || client.listCalled {
		t.Fatalf("status=%d called=%v body=%s", response.Code, client.listCalled, response.Body.String())
	}
}

func TestKubeHandlerRejectsOversizedUpdate(t *testing.T) {
	client := &fakeKubeClient{}
	router := kubeTestRouter(client, allowPermissions{})
	body := `{"container":"api","image":"` + strings.Repeat("x", int(maxKubeUpdateBodyBytes)) + `"}`
	request := httptest.NewRequest(
		http.MethodPatch, "/api/v1/kube/namespaces/test/deployments/api/image", strings.NewReader(body),
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusRequestEntityTooLarge || client.update.Container != "" {
		t.Fatalf("status=%d update=%#v body=%s", response.Code, client.update, response.Body.String())
	}
}

func TestKubeHandlerRejectsUnknownUpdateFieldsBeforeCallingPipeline(t *testing.T) {
	client := &fakeKubeClient{}
	router := kubeTestRouter(client, allowPermissions{})
	request := httptest.NewRequest(
		http.MethodPatch,
		"/api/v1/kube/namespaces/test/deployments/api/image",
		strings.NewReader(`{"container":"api","image":"example/api:v2","replicas":9}`),
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || client.update.Container != "" {
		t.Fatalf("status=%d update=%#v body=%s", response.Code, client.update, response.Body.String())
	}
}

func TestKubeHandlerMapsDownstreamForbiddenToContractFailure(t *testing.T) {
	client := &fakeKubeClient{err: &RemoteError{
		Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "cluster detail", RequestID: "pipeline-kube-2",
	}}
	router := kubeTestRouter(client, allowPermissions{})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(
		http.MethodGet, "/api/v1/kube/namespaces/test/deployments", nil,
	))
	if response.Code != http.StatusBadGateway || strings.Contains(response.Body.String(), "cluster detail") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestKubeHandlerPreservesExpiredSnapshotSignal(t *testing.T) {
	client := &fakeKubeClient{err: &RemoteError{
		Status: http.StatusGone, Code: "KUBERNETES_RESOURCE_EXPIRED", Message: "internal revision 99",
	}}
	router := kubeTestRouter(client, allowPermissions{})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(
		http.MethodGet, "/api/v1/kube/namespaces/test/deployments?continue=opaque", nil,
	))
	if response.Code != http.StatusGone || strings.Contains(response.Body.String(), "revision 99") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func kubeTestRouter(client KubeClient, permissions rbac.PermissionChecker) http.Handler {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine := gin.New()
	engine.Use(middleware.RequestID(), middleware.ErrorHandler(logger))
	authRequired := func(c *gin.Context) {
		auth.SetIdentity(c, auth.Identity{User: user.UserResponse{ID: 7}})
		c.Next()
	}
	NewKubeHandler(client, authRequired, permissions, logger).RegisterRoutes(engine.Group("/api/v1"))
	return engine
}

var _ KubeClient = (*fakeKubeClient)(nil)
var _ rbac.PermissionChecker = denyPermissions{}
