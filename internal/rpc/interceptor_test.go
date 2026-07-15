package rpc

import (
	"context"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type testServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s testServerStream) Context() context.Context { return s.ctx }

func incomingAuthorization(values ...string) context.Context {
	md := metadata.MD{}
	md.Set("authorization", values...)
	return metadata.NewIncomingContext(context.Background(), md)
}

func TestRequireServiceTokenRejectsRawAndDuplicateMetadata(t *testing.T) {
	interceptor := RequireServiceToken("stage19-service-token")
	tests := []context.Context{
		incomingAuthorization("stage19-service-token"),
		incomingAuthorization("Bearer stage19-service-token", "Bearer stage19-service-token"),
	}
	for _, ctx := range tests {
		called := false
		_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{}, func(context.Context, any) (any, error) {
			called = true
			return nil, nil
		})
		if status.Code(err) != codes.Unauthenticated || called {
			t.Fatalf("code=%s called=%v", status.Code(err), called)
		}
	}
}

func TestRequireServiceTokenAlsoProtectsStreamRPC(t *testing.T) {
	interceptor := RequireServiceTokenStream("stage19-service-token")
	called := false
	err := interceptor(nil, testServerStream{ctx: incomingAuthorization("Bearer wrong-service-token")}, &grpc.StreamServerInfo{}, func(any, grpc.ServerStream) error {
		called = true
		return nil
	})
	if status.Code(err) != codes.Unauthenticated || called {
		t.Fatalf("code=%s called=%v", status.Code(err), called)
	}
	err = interceptor(nil, testServerStream{ctx: incomingAuthorization("Bearer stage19-service-token")}, &grpc.StreamServerInfo{}, func(any, grpc.ServerStream) error {
		called = true
		return nil
	})
	if err != nil || !called {
		t.Fatalf("err=%v called=%v", err, called)
	}
}
