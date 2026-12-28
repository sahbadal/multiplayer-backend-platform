package middleware

import (
	"context"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// healthMethodPrefix covers grpc.health.v1.Health/Check and /Watch.
const healthMethodPrefix = "/grpc.health.v1.Health/"

// SkipHealthChecks runs next for every RPC except the standard gRPC health
// service, so container health probes don't need a token.
func SkipHealthChecks(next grpc.UnaryServerInterceptor) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {
		if strings.HasPrefix(info.FullMethod, healthMethodPrefix) {
			return handler(ctx, req)
		}
		return next(ctx, req, info, handler)
	}
}

// RegisterHealth adds the standard gRPC health service, reporting SERVING.
// Call the returned func on shutdown so probes see NOT_SERVING while the
// server drains.
func RegisterHealth(s *grpc.Server) func() {
	h := health.NewServer()
	healthpb.RegisterHealthServer(s, h)
	h.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	return h.Shutdown
}
