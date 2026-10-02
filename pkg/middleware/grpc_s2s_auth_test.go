package middleware

import (
	"context"
	"testing"
	"time"

	"github.com/sahbadal/multiplayer-backend-platform/internal/testutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	protectedMethod   = "/matchmaker.MatchmakerService/EndMatch"
	unprotectedMethod = "/matchmaker.MatchmakerService/JoinQueue"
)

var testS2SKey = testutil.RandomKeyHex()

func newTestS2S(t *testing.T) *S2STokenService {
	t.Helper()
	svc, err := NewS2STokenService(testS2SKey, time.Minute)
	if err != nil {
		t.Fatalf("NewS2STokenService: %v", err)
	}
	return svc
}

// ctxWithAuth builds an incoming gRPC context carrying the authorization header.
func ctxWithAuth(header string) context.Context {
	md := metadata.Pairs("authorization", header)
	return metadata.NewIncomingContext(context.Background(), md)
}

// callInterceptor runs the interceptor and reports whether the handler ran
// and which match_id (if any) it saw in its context.
func callInterceptor(
	ctx context.Context,
	interceptor grpc.UnaryServerInterceptor,
	method string,
) (handlerCalled bool, matchID string, err error) {
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		handlerCalled = true
		matchID, _ = GetS2SMatchID(ctx)
		return "ok", nil
	}
	_, err = interceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: method}, handler)
	return handlerCalled, matchID, err
}

func assertCode(t *testing.T, err error, want codes.Code) {
	t.Helper()
	if got := status.Code(err); got != want {
		t.Fatalf("expected code %v, got %v (err=%v)", want, got, err)
	}
}

func TestS2SForMethods_UnprotectedMethod_SkipsAuth(t *testing.T) {
	interceptor := GRPCS2SAuthForMethods(newTestS2S(t), protectedMethod)

	called, _, err := callInterceptor(context.Background(), interceptor, unprotectedMethod)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatal("handler should run for unprotected method without a token")
	}
}

func TestS2SForMethods_ProtectedMethod_MissingMetadata(t *testing.T) {
	interceptor := GRPCS2SAuthForMethods(newTestS2S(t), protectedMethod)

	called, _, err := callInterceptor(context.Background(), interceptor, protectedMethod)
	assertCode(t, err, codes.Unauthenticated)
	if called {
		t.Fatal("handler must not run without metadata")
	}
}

func TestS2SForMethods_ProtectedMethod_MissingToken(t *testing.T) {
	interceptor := GRPCS2SAuthForMethods(newTestS2S(t), protectedMethod)
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("other", "x"))

	called, _, err := callInterceptor(ctx, interceptor, protectedMethod)
	assertCode(t, err, codes.Unauthenticated)
	if called {
		t.Fatal("handler must not run without a token")
	}
}

func TestS2SForMethods_ProtectedMethod_WrongFormat(t *testing.T) {
	svc := newTestS2S(t)
	token, _ := svc.Issue("match-1")
	interceptor := GRPCS2SAuthForMethods(svc, protectedMethod)

	_, _, err := callInterceptor(ctxWithAuth("Token "+token), interceptor, protectedMethod)
	assertCode(t, err, codes.Unauthenticated)
}

func TestS2SForMethods_ProtectedMethod_InvalidToken(t *testing.T) {
	interceptor := GRPCS2SAuthForMethods(newTestS2S(t), protectedMethod)

	_, _, err := callInterceptor(ctxWithAuth("Bearer not-a-real-token"), interceptor, protectedMethod)
	assertCode(t, err, codes.Unauthenticated)
}

func TestS2SForMethods_ProtectedMethod_ValidToken_SetsMatchID(t *testing.T) {
	svc := newTestS2S(t)
	token, _ := svc.Issue("match-1")
	interceptor := GRPCS2SAuthForMethods(svc, protectedMethod)

	called, matchID, err := callInterceptor(ctxWithAuth("Bearer "+token), interceptor, protectedMethod)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatal("handler should run with a valid token")
	}
	if matchID != "match-1" {
		t.Fatalf("expected match_id match-1 in context, got %q", matchID)
	}
}

func TestS2SForMethods_LowercaseBearer_Accepted(t *testing.T) {
	svc := newTestS2S(t)
	token, _ := svc.Issue("match-1")
	interceptor := GRPCS2SAuthForMethods(svc, protectedMethod)

	_, _, err := callInterceptor(ctxWithAuth("bearer "+token), interceptor, protectedMethod)
	if err != nil {
		t.Fatalf("lowercase bearer should be accepted, got %v", err)
	}
}

func TestS2SInterceptor_AllMethodsProtected(t *testing.T) {
	interceptor := GRPCS2SAuthInterceptor(newTestS2S(t))

	_, _, err := callInterceptor(context.Background(), interceptor, unprotectedMethod)
	assertCode(t, err, codes.Unauthenticated)
}
