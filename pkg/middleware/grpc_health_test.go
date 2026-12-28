package middleware

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc"
)

func TestSkipHealthChecks(t *testing.T) {
	blocked := errors.New("blocked by auth")
	auth := func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		return nil, blocked
	}
	interceptor := SkipHealthChecks(auth)
	handler := func(ctx context.Context, req interface{}) (interface{}, error) { return "ok", nil }

	if _, err := interceptor(context.Background(), nil,
		&grpc.UnaryServerInfo{FullMethod: "/grpc.health.v1.Health/Check"}, handler); err != nil {
		t.Fatalf("health check must skip auth, got %v", err)
	}

	if _, err := interceptor(context.Background(), nil,
		&grpc.UnaryServerInfo{FullMethod: "/profile.ProfileService/GetInventory"}, handler); !errors.Is(err, blocked) {
		t.Fatalf("other RPCs must still go through auth, got %v", err)
	}
}
