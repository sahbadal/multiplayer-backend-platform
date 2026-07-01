package middleware

import (
	"context"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type ContextKey string

const S2SMatchIDKey ContextKey = "s2s_match_id"

func GRPCS2SAuthInterceptor(verifier *S2STokenService) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {
		md, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			return nil, status.Error(codes.Unauthenticated, "metadata is missing")
		}

		values := md.Get("authorization")
		if len(values) == 0 {
			return nil, status.Error(codes.Unauthenticated, "s2s token is missing")
		}

		authHeader := values[0]
		if !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
			return nil, status.Error(codes.Unauthenticated, "invalid s2s token format")
		}

		matchID, err := verifier.Verify(authHeader[7:])
		if err != nil {
			return nil, status.Errorf(codes.Unauthenticated, "invalid s2s token: %v", err)
		}

		newCtx := context.WithValue(ctx, S2SMatchIDKey, matchID)
		return handler(newCtx, req)
	}
}

func GetS2SMatchID(ctx context.Context) (string, bool) {
	matchID, ok := ctx.Value(S2SMatchIDKey).(string)
	return matchID, ok
}
