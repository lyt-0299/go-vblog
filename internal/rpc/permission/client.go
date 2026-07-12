package permission

import (
	"context"
	"fmt"
	"time"

	permissionv1 "vblog-stage1-book-api/gen/vblog/permission/v1"
	"vblog-stage1-book-api/internal/rbac"
)

// ClientAdapter 让生成的 gRPC Client 满足 RBAC 领域层定义的 PolicyClient。
type ClientAdapter struct {
	client  permissionv1.PermissionServiceClient
	timeout time.Duration
}

func NewClientAdapter(client permissionv1.PermissionServiceClient, timeout time.Duration) (*ClientAdapter, error) {
	if client == nil {
		return nil, fmt.Errorf("permission grpc client is required")
	}
	if timeout <= 0 {
		timeout = 800 * time.Millisecond
	}
	return &ClientAdapter{client: client, timeout: timeout}, nil
}

func (c *ClientAdapter) Decide(ctx context.Context, request rbac.DecisionRequest) (rbac.Decision, error) {
	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	response, err := c.client.Decide(callCtx, &permissionv1.DecideRequest{
		SubjectId: uint64(request.SubjectID),
		Service:   request.Service,
		Action:    request.Action,
		Resource:  request.Resource,
		RequestId: request.RequestID,
	})
	if err != nil {
		return rbac.Decision{}, fmt.Errorf("permission RPC Decide: %w", err)
	}
	return rbac.Decision{
		Allowed: response.GetAllowed(), Reason: response.GetReason(), DecisionID: response.GetDecisionId(),
		PolicyVersion: response.GetPolicyVersion(), ExpiresAt: time.Unix(response.GetExpiresUnix(), 0),
	}, nil
}
