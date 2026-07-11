package permission

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	permissionv1 "vblog-stage1-book-api/gen/vblog/permission/v1"
	"vblog-stage1-book-api/internal/rbac"
)

type Server struct {
	permissionv1.UnimplementedPermissionServiceServer
	checker rbac.PermissionChecker
	version string
	clock   func() time.Time
}

func NewServer(checker rbac.PermissionChecker, version string) (*Server, error) {
	if checker == nil || version == "" {
		return nil, fmt.Errorf("permission checker and policy version are required")
	}
	return &Server{checker: checker, version: version, clock: time.Now}, nil
}

func (s *Server) Decide(ctx context.Context, request *permissionv1.DecideRequest) (*permissionv1.DecideResponse, error) {
	if request.GetSubjectId() == 0 || request.GetService() == "" || request.GetAction() == "" {
		return nil, status.Error(codes.InvalidArgument, "subject_id, service and action are required")
	}
	allowed, err := s.checker.HasPermission(ctx, uint(request.GetSubjectId()), request.GetAction())
	if err != nil {
		return nil, status.Error(codes.Unavailable, "permission decision unavailable")
	}
	reason := "policy_denied"
	if allowed {
		reason = "policy_allowed"
	}
	return &permissionv1.DecideResponse{
		Allowed:       allowed,
		Reason:        reason,
		DecisionId:    uuid.NewString(),
		PolicyVersion: s.version,
		ExpiresUnix:   s.clock().Add(30 * time.Second).Unix(),
	}, nil
}

// WatchPolicy 演示 server-streaming 的生命周期：发送方只有当前 Handler，一个 stream 不并发 Send。
func (s *Server) WatchPolicy(request *permissionv1.WatchPolicyRequest, stream permissionv1.PermissionService_WatchPolicyServer) error {
	if request.GetService() == "" {
		return status.Error(codes.InvalidArgument, "service is required")
	}
	if request.GetAfterVersion() == s.version {
		<-stream.Context().Done()
		return status.FromContextError(stream.Context().Err()).Err()
	}
	return stream.Send(&permissionv1.WatchPolicyResponse{
		PolicyVersion: s.version,
		OccurredUnix:  s.clock().Unix(),
	})
}

// SyncDecisions 演示双向流的最小安全循环：单 goroutine Recv、判定、Send，取消由 stream.Context 传播。
func (s *Server) SyncDecisions(stream permissionv1.PermissionService_SyncDecisionsServer) error {
	for {
		request, err := stream.Recv()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if request.GetDecision() == nil {
			return status.Error(codes.InvalidArgument, "decision is required")
		}

		response, err := s.Decide(stream.Context(), request.GetDecision())
		if err != nil {
			return err
		}
		if err := stream.Send(&permissionv1.SyncDecisionsResponse{Decision: response}); err != nil {
			return err
		}
	}
}
