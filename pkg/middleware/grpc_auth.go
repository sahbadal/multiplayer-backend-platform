package middleware

import (
	"context"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// gRPC version of RequireAuth
func GRPCAuthInterceptor(verifier TokenVerifier) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {

		// 1. Extract Metadata from gRPC Context
		md, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			return nil, status.Error(codes.Unauthenticated, "metadata is missing")
		}

		// 2. Get Authorization Header
		values := md.Get("authorization")
		if len(values) == 0 {
			return nil, status.Error(codes.Unauthenticated, "authorization token is missing")
		}

		authHeader := values[0]
		if !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
			return nil, status.Error(codes.Unauthenticated, "invalid token format")
		}

		tokenString := authHeader[7:]

		// 3. Verify Token
		userID, err := verifier.VerifyToken(tokenString)
		if err != nil {
			return nil, status.Errorf(codes.Unauthenticated, "invalid token: %v", err)
		}

		// 4. Add UserID to Context
		newCtx := context.WithValue(ctx, UserIDKey, userID)

		// 5. Next Handler
		return handler(newCtx, req)
	}
}
