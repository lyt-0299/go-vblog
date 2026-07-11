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
