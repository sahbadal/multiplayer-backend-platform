package middleware

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

// GRPCLogger logs every unary RPC with structured fields.
// Tracing (spans, trace_id) removed for now — add back when OTel comes in.
func GRPCLogger() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		start := time.Now()
		reqID := generateGRPCRequestID()

		// Extract peer IP and user ID for logging
		ip := "unknown"
		if p, ok := peer.FromContext(ctx); ok {
			ip = p.Addr.String()
		}
		userID, _ := GetUserID(ctx)

		resp, err := handler(ctx, req)

		code := codes.OK
		if err != nil {
			code = status.Code(err)
		}

		attrs := []any{
			slog.String("req_id", reqID),
			slog.String("method", info.FullMethod),
			slog.String("ip", ip),
			slog.String("user_id", userID),
			slog.String("code", code.String()),
			slog.String("duration", formatDuration(time.Since(start))),
		}

		switch {
		case code == codes.OK:
			slog.InfoContext(ctx, "grpc request completed", attrs...)
		case code == codes.Unauthenticated, code == codes.PermissionDenied:
			slog.WarnContext(ctx, "grpc request warn", attrs...)
		default:
			slog.ErrorContext(ctx, "grpc request failed", attrs...)
		}

		return resp, err
	}
}

func generateGRPCRequestID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
