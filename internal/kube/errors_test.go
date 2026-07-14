package kube

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation/field"
)

func TestClassifyError(t *testing.T) {
	forbidden := apierrors.NewForbidden(
		schema.GroupResource{Resource: "pods"},
		"demo",
		errors.New("denied"),
	)
	invalid := apierrors.NewInvalid(
		schema.GroupKind{Group: "apps", Kind: "Deployment"},
		"demo",
		field.ErrorList{field.Invalid(field.NewPath("spec", "replicas"), -1, "must not be negative")},
	)

	tests := []struct {
		name        string
		err         error
		mode        IdentityMode
		kind        FailureKind
		status      int
		retryAfter  time.Duration
		shouldWrite bool
	}{
		{
			name: "request canceled is propagated without another response",
			err:  context.Canceled, kind: FailureCanceled, status: 0, shouldWrite: false,
		},
		{
			name: "deadline is a gateway timeout",
			err:  context.DeadlineExceeded, kind: FailureTimeout, status: http.StatusGatewayTimeout, shouldWrite: true,
		},
		{
			name: "rejected machine credential is a dependency failure",
			err:  apierrors.NewUnauthorized("expired token"), kind: FailureCredentialRejected, status: http.StatusBadGateway, shouldWrite: true,
		},
		{
			name: "shared machine identity forbidden is a dependency failure",
			err:  forbidden, mode: SharedMachineIdentity, kind: FailureDependency, status: http.StatusBadGateway, shouldWrite: true,
		},
		{
			name: "controlled impersonated user forbidden is user facing",
			err:  forbidden, mode: ImpersonatedUserIdentity, kind: FailureForbidden, status: http.StatusForbidden, shouldWrite: true,
		},
		{
			name: "not found",
			err:  apierrors.NewNotFound(schema.GroupResource{Resource: "pods"}, "demo"), kind: FailureNotFound, status: http.StatusNotFound, shouldWrite: true,
		},
		{
			name: "conflict",
			err:  apierrors.NewConflict(schema.GroupResource{Resource: "deployments"}, "demo", errors.New("changed")), kind: FailureConflict, status: http.StatusConflict, shouldWrite: true,
		},
		{
			name: "dependency rate limit keeps retry after",
			err:  apierrors.NewTooManyRequests("slow down", 7), kind: FailureRateLimited, status: http.StatusServiceUnavailable, retryAfter: 7 * time.Second, shouldWrite: true,
		},
		{
			name: "invalid Kubernetes object keeps 422 semantics",
			err:  invalid, kind: FailureInvalid, status: http.StatusUnprocessableEntity, shouldWrite: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			failure := ClassifyError(tt.err, tt.mode)
			if failure == nil {
				t.Fatal("expected a classified failure")
			}
			if failure.Kind != tt.kind || failure.HTTPStatus != tt.status || failure.RetryAfter != tt.retryAfter {
				t.Fatalf("failure=%+v", failure)
			}
			if failure.ShouldWriteResponse() != tt.shouldWrite {
				t.Fatalf("ShouldWriteResponse=%v", failure.ShouldWriteResponse())
			}
			if !errors.Is(failure, tt.err) {
				t.Fatal("classified failure must preserve the original cause")
			}
		})
	}
}

func TestClassifyErrorAcceptsNil(t *testing.T) {
	if failure := ClassifyError(nil, SharedMachineIdentity); failure != nil {
		t.Fatalf("failure=%v want=nil", failure)
	}
}
