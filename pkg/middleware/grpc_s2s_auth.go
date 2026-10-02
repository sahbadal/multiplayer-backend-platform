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

const bearerPrefix = "bearer "

// GRPCS2SAuthInterceptor enforces S2S auth on every RPC of the server.
// Use it for servers that are only called by game servers (e.g. persistence).
func GRPCS2SAuthInterceptor(verifier *S2STokenService) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {
		newCtx, err := authenticateS2S(ctx, verifier)
		if err != nil {
			return nil, err
		}
		return handler(newCtx, req)
	}
}

// GRPCS2SAuthForMethods enforces S2S auth only on the listed full method names
// (e.g. "/matchmaker.MatchmakerService/EndMatch"). Other RPCs pass through
// untouched — needed for servers that mix player-facing and server-facing RPCs.
func GRPCS2SAuthForMethods(verifier *S2STokenService, methods ...string) grpc.UnaryServerInterceptor {
	protected := make(map[string]struct{}, len(methods))
	for _, m := range methods {
		protected[m] = struct{}{}
	}

	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {
		if _, ok := protected[info.FullMethod]; !ok {
			return handler(ctx, req)
		}

		newCtx, err := authenticateS2S(ctx, verifier)
		if err != nil {
			return nil, err
		}
		return handler(newCtx, req)
	}
}

// authenticateS2S reads the "authorization: Bearer <token>" metadata,
// verifies the S2S token and stores the match_id claim in the context.
func authenticateS2S(ctx context.Context, verifier *S2STokenService) (context.Context, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "metadata is missing")
	}

	values := md.Get("authorization")
	if len(values) == 0 {
		return nil, status.Error(codes.Unauthenticated, "s2s token is missing")
	}

	authHeader := values[0]
	if !strings.HasPrefix(strings.ToLower(authHeader), bearerPrefix) {
		return nil, status.Error(codes.Unauthenticated, "invalid s2s token format")
	}

	matchID, err := verifier.Verify(authHeader[len(bearerPrefix):])
	if err != nil {
		// don't leak internal parse details to the caller
		return nil, status.Error(codes.Unauthenticated, "invalid s2s token")
	}

	return context.WithValue(ctx, S2SMatchIDKey, matchID), nil
}

func GetS2SMatchID(ctx context.Context) (string, bool) {
	matchID, ok := ctx.Value(S2SMatchIDKey).(string)
	return matchID, ok
}
