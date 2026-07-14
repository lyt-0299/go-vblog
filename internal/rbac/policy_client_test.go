package rbac

import (
	"context"
	"errors"
	"testing"
	"time"
)

type policyClientFunc func(context.Context, DecisionRequest) (Decision, error)

func (f policyClientFunc) Decide(ctx context.Context, req DecisionRequest) (Decision, error) {
	return f(ctx, req)
}

func TestRemotePermissionCheckerFailsClosed(t *testing.T) {
	client := policyClientFunc(func(ctx context.Context, _ DecisionRequest) (Decision, error) {
		<-ctx.Done()
		return Decision{}, ctx.Err()
	})
	checker := NewRemotePermissionChecker(client, "cmdb", 10*time.Millisecond)
	allowed, err := checker.HasPermission(context.Background(), 7, "cmdb:host:write")
	if allowed || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("allowed=%v error=%v", allowed, err)
	}
}

func TestRemotePermissionCheckerMapsDecisionRequest(t *testing.T) {
	tests := []struct {
		name    string
		allowed bool
	}{
		{name: "allow", allowed: true},
		{name: "deny", allowed: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got DecisionRequest
			client := policyClientFunc(func(_ context.Context, req DecisionRequest) (Decision, error) {
				got = req
				return Decision{Allowed: tt.allowed}, nil
			})
			checker := NewRemotePermissionChecker(client, " cmdb ", time.Second)
			allowed, err := checker.HasPermission(context.Background(), 7, " cmdb:host:list ")
			if err != nil || allowed != tt.allowed {
				t.Fatalf("allowed=%v error=%v", allowed, err)
			}
			if got.SubjectID != 7 || got.Service != "cmdb" || got.Action != "cmdb:host:list" {
				t.Fatalf("unexpected decision request: %#v", got)
			}
		})
	}
}

func TestRemotePermissionCheckerRejectsInvalidDependenciesAndInputs(t *testing.T) {
	var checker *RemotePermissionChecker
	if allowed, err := checker.HasPermission(context.Background(), 7, PermissionCMDBHostList); allowed || err == nil {
		t.Fatalf("nil checker allowed=%v error=%v", allowed, err)
	}

	checker = NewRemotePermissionChecker(nil, "cmdb", time.Second)
	if allowed, err := checker.HasPermission(context.Background(), 7, PermissionCMDBHostList); allowed || err == nil {
		t.Fatalf("nil client allowed=%v error=%v", allowed, err)
	}

	checker = NewRemotePermissionChecker(policyClientFunc(func(context.Context, DecisionRequest) (Decision, error) {
		return Decision{Allowed: true}, nil
	}), "", time.Second)
	if allowed, err := checker.HasPermission(context.Background(), 0, ""); allowed || err == nil {
		t.Fatalf("invalid request allowed=%v error=%v", allowed, err)
	}
}
