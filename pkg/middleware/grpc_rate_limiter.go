package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"time"

	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

// GRPCRateLimiter limits calls per method and per caller.
//
// Place it AFTER the auth interceptor: authenticated calls are then limited
// per user, so many players coming through one service (same IP) don't share
// one bucket. Unauthenticated calls fall back to the peer IP.
// Client-sent X-Forwarded-For metadata is ignored on purpose (it is spoofable).
func GRPCRateLimiter(store cache.SessionStore, limit int, window time.Duration) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {
		caller := "ip:" + peerIP(ctx)
		if userID, err := GetUserID(ctx); err == nil {
			caller = "user:" + userID
		}

		key := fmt.Sprintf("grpc_rate:%s:%s", info.FullMethod, caller)

		count, err := store.Increment(ctx, key)
		if err != nil {
			slog.Warn("rate limiter error", "err", err)
			return handler(ctx, req)
		}

		if count == 1 {
			store.Expire(ctx, key, window)
		}

		if count > int64(limit) {
			slog.Warn("rate limit exceeded", "caller", caller, "method", info.FullMethod)
			return nil, status.Errorf(codes.ResourceExhausted, "too many requests, try after %s", window.String())
		}

		return handler(ctx, req)
	}
}

func peerIP(ctx context.Context) string {
	p, ok := peer.FromContext(ctx)
	if !ok || p.Addr == nil {
		return "unknown"
	}
	addr := p.Addr.String()
	if host, _, err := net.SplitHostPort(addr); err == nil {
		return host
	}
	return addr
}
