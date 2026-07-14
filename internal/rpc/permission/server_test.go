package permission

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	permissionv1 "vblog-stage1-book-api/gen/vblog/permission/v1"
	"vblog-stage1-book-api/internal/rbac"
)

type checkerFunc func(context.Context, uint, string) (bool, error)

func (f checkerFunc) HasPermission(ctx context.Context, userID uint, action string) (bool, error) {
	return f(ctx, userID, action)
}

func TestPermissionServiceOverBufconn(t *testing.T) {
	listener := bufconn.Listen(1 << 20)
	grpcServer := grpc.NewServer()
	server, err := NewServer(checkerFunc(func(_ context.Context, userID uint, action string) (bool, error) {
		return userID == 7 && action == rbac.PermissionCMDBHostList, nil
	}), "policy-v1")
	if err != nil {
		t.Fatal(err)
	}
	server.clock = func() time.Time { return time.Unix(100, 0) }
	permissionv1.RegisterPermissionServiceServer(grpcServer, server)
	go func() { _ = grpcServer.Serve(listener) }()
	t.Cleanup(grpcServer.Stop)

	conn, err := grpc.NewClient("passthrough:///bufconn",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	client := permissionv1.NewPermissionServiceClient(conn)
	response, err := client.Decide(context.Background(), &permissionv1.DecideRequest{
		SubjectId: 7, Service: "cmdb", Action: rbac.PermissionCMDBHostList,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !response.GetAllowed() || response.GetExpiresUnix() != 130 {
		t.Fatalf("unexpected response: %v", response)
	}

	stream, err := client.SyncDecisions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, subjectID := range []uint64{7, 8} {
		if err := stream.Send(&permissionv1.SyncDecisionsRequest{Decision: &permissionv1.DecideRequest{
			SubjectId: subjectID, Service: "cmdb", Action: rbac.PermissionCMDBHostList,
		}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := stream.CloseSend(); err != nil {
		t.Fatal(err)
	}
	first, err := stream.Recv()
	if err != nil || !first.GetDecision().GetAllowed() {
		t.Fatalf("first stream response = %v, error = %v", first, err)
	}
	second, err := stream.Recv()
	if err != nil || second.GetDecision().GetAllowed() {
		t.Fatalf("second stream response = %v, error = %v", second, err)
	}
	if _, err := stream.Recv(); err != io.EOF {
		t.Fatalf("stream end error = %v, want EOF", err)
	}
}

func TestPermissionServiceMapsDependencyFailure(t *testing.T) {
	server, err := NewServer(checkerFunc(func(context.Context, uint, string) (bool, error) {
		return false, errors.New("database down")
	}), "policy-v1")
	if err != nil {
		t.Fatal(err)
	}
	_, err = server.Decide(context.Background(), &permissionv1.DecideRequest{SubjectId: 1, Service: "cmdb", Action: "read"})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("code = %s error = %v", status.Code(err), err)
	}
}
