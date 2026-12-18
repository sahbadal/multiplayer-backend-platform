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
	svcProtectedMethod = "/matchmaker.MatchmakerService/JoinQueue"
	svcOpenMethod      = "/matchmaker.MatchmakerService/EndMatch"
)

func newTestServiceTokens(t *testing.T, key string, ttl time.Duration) *ServiceTokenService {
	t.Helper()
	svc, err := NewServiceTokenService(key, ttl)
	if err != nil {
		t.Fatalf("NewServiceTokenService: %v", err)
	}
	return svc
}

func callServiceInterceptor(t *testing.T, verifier *ServiceTokenService, method, token string) (string, error) {
	t.Helper()
	interceptor := GRPCServiceAuthForMethods(verifier, map[string][]string{
		svcProtectedMethod: {ServiceSocial},
	})

	ctx := context.Background()
	if token != "" {
		ctx = metadata.NewIncomingContext(ctx, metadata.Pairs(ServiceTokenMetadataKey, token))
	}

	var gotService string
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		gotService, _ = ctx.Value(ServiceNameKey).(string)
		return "ok", nil
	}

	_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: method}, handler)
	return gotService, err
}

func TestServiceToken_IssueAndVerify(t *testing.T) {
	svc := newTestServiceTokens(t, testutil.RandomKeyHex(), time.Minute)

	token, err := svc.Issue(ServiceSocial)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	got, err := svc.Verify(token)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if got != ServiceSocial {
		t.Fatalf("expected %q, got %q", ServiceSocial, got)
	}
}

func TestServiceToken_Expired_Rejected(t *testing.T) {
	key := testutil.RandomKeyHex()
	svc := newTestServiceTokens(t, key, time.Minute)

	// mint an already-expired token with the same key
	expired := &ServiceTokenService{key: svc.key, ttl: -time.Minute}
	token, err := expired.Issue(ServiceSocial)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if _, err := svc.Verify(token); err == nil {
		t.Fatal("expected expired token to be rejected")
	}
}

func TestServiceToken_S2STokenWithSameKey_Rejected(t *testing.T) {
	key := testutil.RandomKeyHex()
	svc := newTestServiceTokens(t, key, time.Minute)

	s2s, err := NewS2STokenService(key, time.Minute)
	if err != nil {
		t.Fatalf("NewS2STokenService: %v", err)
	}
	gameServerToken, err := s2s.Issue("match-1")
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	if _, err := svc.Verify(gameServerToken); err == nil {
		t.Fatal("a game-server s2s token must not pass as a service token")
	}
}

func TestServiceAuth_MissingToken_Unauthenticated(t *testing.T) {
	svc := newTestServiceTokens(t, testutil.RandomKeyHex(), time.Minute)

	_, err := callServiceInterceptor(t, svc, svcProtectedMethod, "")
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("expected Unauthenticated, got %v", err)
	}
}

func TestServiceAuth_InvalidToken_Unauthenticated(t *testing.T) {
	svc := newTestServiceTokens(t, testutil.RandomKeyHex(), time.Minute)
	other := newTestServiceTokens(t, testutil.RandomKeyHex(), time.Minute)

	token, _ := other.Issue(ServiceSocial) // signed with a different key
	_, err := callServiceInterceptor(t, svc, svcProtectedMethod, token)
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("expected Unauthenticated, got %v", err)
	}
}

func TestServiceAuth_WrongService_PermissionDenied(t *testing.T) {
	svc := newTestServiceTokens(t, testutil.RandomKeyHex(), time.Minute)

	token, _ := svc.Issue("profile")
	_, err := callServiceInterceptor(t, svc, svcProtectedMethod, token)
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("expected PermissionDenied, got %v", err)
	}
}

func TestServiceAuth_ValidToken_Passes(t *testing.T) {
	svc := newTestServiceTokens(t, testutil.RandomKeyHex(), time.Minute)

	token, _ := svc.Issue(ServiceSocial)
	got, err := callServiceInterceptor(t, svc, svcProtectedMethod, token)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if got != ServiceSocial {
		t.Fatalf("expected service %q in context, got %q", ServiceSocial, got)
	}
}

func TestServiceAuth_UnlistedMethod_PassesThrough(t *testing.T) {
	svc := newTestServiceTokens(t, testutil.RandomKeyHex(), time.Minute)

	if _, err := callServiceInterceptor(t, svc, svcOpenMethod, ""); err != nil {
		t.Fatalf("unlisted method must pass through, got %v", err)
	}
}

func TestServiceCredentials_CachesToken(t *testing.T) {
	svc := newTestServiceTokens(t, testutil.RandomKeyHex(), time.Minute)
	creds := NewServiceCredentials(svc, ServiceSocial)

	first, err := creds.GetRequestMetadata(context.Background())
	if err != nil {
		t.Fatalf("GetRequestMetadata: %v", err)
	}
	second, _ := creds.GetRequestMetadata(context.Background())

	if first[ServiceTokenMetadataKey] == "" {
		t.Fatal("expected a service token in metadata")
	}
	if first[ServiceTokenMetadataKey] != second[ServiceTokenMetadataKey] {
		t.Fatal("expected the cached token to be reused")
	}
	if _, err := svc.Verify(first[ServiceTokenMetadataKey]); err != nil {
		t.Fatalf("attached token must verify: %v", err)
	}
}
