package middleware

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GRPCDenyMethods rejects the listed RPCs for every caller. It keeps
// internal-only RPCs (like profile GrantReward) off a player-facing server
// without changing the proto.
func GRPCDenyMethods(methods ...string) grpc.UnaryServerInterceptor {
	denied := make(map[string]struct{}, len(methods))
	for _, m := range methods {
		denied[m] = struct{}{}
	}

	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {
		if _, ok := denied[info.FullMethod]; ok {
			return nil, status.Error(codes.PermissionDenied, "this rpc is internal-only")
		}
		return handler(ctx, req)
	}
}
