package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"

	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

func GRPCRateLimiter(store cache.SessionStore, limit int, window time.Duration) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {
		ip := "unknown"

		if md, ok := metadata.FromIncomingContext(ctx); ok {
			if xff := md.Get("x-forwarded-for"); len(xff) > 0 && xff[0] != "" {
				parts := strings.Split(xff[0], ",")
				ip = strings.TrimSpace(parts[0])
			} else if xri := md.Get("x-real-ip"); len(xri) > 0 && xri[0] != "" {
				ip = xri[0]
			}
		}

		if ip == "unknown" {
			if p, ok := peer.FromContext(ctx); ok {
				addr := p.Addr.String()
				if host, _, err := net.SplitHostPort(addr); err == nil {
					ip = host
				} else {
					ip = addr
				}
			}
		}

		key := fmt.Sprintf("grpc_rate:%s:%s", info.FullMethod, ip)

		count, err := store.Increment(ctx, key)
		if err != nil {
			slog.Warn("rate limiter error", "err", err)
			return handler(ctx, req)
		}

		if count == 1 {
			store.Expire(ctx, key, window)
		}

		if count > int64(limit) {
			slog.Warn("rate limit exceeded", "ip", ip, "method", info.FullMethod)
			return nil, status.Errorf(codes.ResourceExhausted, "too many requests, try after %s", window.String())
		}

		return handler(ctx, req)
	}
}
