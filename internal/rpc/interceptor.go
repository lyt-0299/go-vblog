package rpc

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"vblog-stage1-book-api/internal/pkg/requestid"
)

type requestIDKey struct{}

func UnaryRequestContext(log *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		started := time.Now()
		requestID := firstMetadata(ctx, "x-request-id")
		if len(requestID) > 128 || strings.TrimSpace(requestID) == "" {
			requestID = requestid.New()
		}
		ctx = context.WithValue(ctx, requestIDKey{}, requestID)
		response, err := handler(ctx, req)
		log.Info("grpc request completed",
			"method", info.FullMethod,
			"request_id", requestID,
			"code", status.Code(err).String(),
			"duration", time.Since(started),
		)
		return response, err
	}
}

func RequireServiceToken(expected string) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if !validServiceToken(ctx, expected) {
			return nil, status.Error(codes.Unauthenticated, "service credential rejected")
		}
		return handler(ctx, req)
	}
}

// RequireServiceTokenStream 保护 server-streaming、client-streaming 和 bidi-streaming。
// UnaryServerInterceptor 不会自动作用于 Stream RPC，装配 Server 时必须同时注册两者。
func RequireServiceTokenStream(expected string) grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		if !validServiceToken(stream.Context(), expected) {
			return status.Error(codes.Unauthenticated, "service credential rejected")
		}
		return handler(srv, stream)
	}
}

func validServiceToken(ctx context.Context, expected string) bool {
	values := metadata.ValueFromIncomingContext(ctx, "authorization")
	if len(expected) < 16 || len(values) != 1 || !strings.HasPrefix(values[0], "Bearer ") {
		return false
	}
	provided := strings.TrimPrefix(values[0], "Bearer ")
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

func firstMetadata(ctx context.Context, key string) string {
	values := metadata.ValueFromIncomingContext(ctx, key)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func RequestIDFromContext(ctx context.Context) string {
	value, _ := ctx.Value(requestIDKey{}).(string)
	return value
}
