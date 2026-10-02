package persistence

import (
	"context"
	"errors"
	"testing"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/persistence"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/middleware"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakePublisher struct {
	called bool
	req    *pb.MatchResultRequest
	err    error
}

func (f *fakePublisher) PublishMatchResult(ctx context.Context, req *pb.MatchResultRequest) error {
	f.called = true
	f.req = req
	return f.err
}

// fakeGuard is an in-memory MatchGuard.
type fakeGuard struct {
	active   map[string]*ActiveMatch
	claimed  map[string]bool
	getErr   error
	released bool
}

func newFakeGuard() *fakeGuard {
	return &fakeGuard{
		active:  map[string]*ActiveMatch{"match-123": testActiveMatch()},
		claimed: map[string]bool{},
	}
}

func (f *fakeGuard) GetActiveMatch(ctx context.Context, matchID string) (*ActiveMatch, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	m, ok := f.active[matchID]
	if !ok {
		return nil, ErrMatchNotActive
	}
	return m, nil
}

func (f *fakeGuard) ClaimResult(ctx context.Context, matchID string) (bool, error) {
	if f.claimed[matchID] {
		return false, nil
	}
	f.claimed[matchID] = true
	return true, nil
}

func (f *fakeGuard) ReleaseResult(ctx context.Context, matchID string) error {
	f.released = true
	delete(f.claimed, matchID)
	return nil
}

func newS2SContext(matchID string) context.Context {
	return context.WithValue(context.Background(), middleware.S2SMatchIDKey, matchID)
}

func newTestServer(publisher *fakePublisher, guard *fakeGuard) *Server {
	return NewServer(publisher, guard, testLimits())
}

func assertCode(t *testing.T, err error, want codes.Code) {
	t.Helper()
	if got := status.Code(err); got != want {
		t.Fatalf("expected %v, got %v (err=%v)", want, got, err)
	}
}

func TestServer_SubmitMatchResult_AcceptsValidPayload(t *testing.T) {
	publisher := &fakePublisher{}
	server := newTestServer(publisher, newFakeGuard())

	req := validRequest()
	res, err := server.SubmitMatchResult(newS2SContext(req.MatchId), req)
	if err != nil {
		t.Fatalf("SubmitMatchResult failed: %v", err)
	}
	if !res.Accepted || res.MatchId != "match-123" {
		t.Fatalf("unexpected response: %+v", res)
	}
	if !publisher.called {
		t.Fatal("expected publisher to be called")
	}
}

func TestServer_SubmitMatchResult_RejectsInvalidPayload(t *testing.T) {
	publisher := &fakePublisher{}
	server := newTestServer(publisher, newFakeGuard())

	req := validRequest()
	req.Mode = ""

	_, err := server.SubmitMatchResult(newS2SContext(req.MatchId), req)
	assertCode(t, err, codes.InvalidArgument)
	if publisher.called {
		t.Fatal("publisher should not be called for invalid payload")
	}
}

func TestServer_SubmitMatchResult_RejectsMissingS2SContext(t *testing.T) {
	publisher := &fakePublisher{}
	server := newTestServer(publisher, newFakeGuard())

	_, err := server.SubmitMatchResult(context.Background(), validRequest())
	assertCode(t, err, codes.Unauthenticated)
	if publisher.called {
		t.Fatal("publisher should not be called")
	}
}

func TestServer_SubmitMatchResult_RejectsMatchIDMismatch(t *testing.T) {
	publisher := &fakePublisher{}
	server := newTestServer(publisher, newFakeGuard())

	_, err := server.SubmitMatchResult(newS2SContext("other-match"), validRequest())
	assertCode(t, err, codes.PermissionDenied)
	if publisher.called {
		t.Fatal("publisher should not be called")
	}
}

func TestServer_SubmitMatchResult_RejectsOverRewardLimit(t *testing.T) {
	publisher := &fakePublisher{}
	server := newTestServer(publisher, newFakeGuard())

	req := validRequest()
	req.Players[0].CoinsEarned = 100_000_000

	_, err := server.SubmitMatchResult(newS2SContext(req.MatchId), req)
	assertCode(t, err, codes.InvalidArgument)
	if publisher.called {
		t.Fatal("publisher should not be called")
	}
}

func TestServer_SubmitMatchResult_RejectsInactiveMatch(t *testing.T) {
	publisher := &fakePublisher{}
	guard := newFakeGuard()
	delete(guard.active, "match-123") // e.g. EndMatch already called

	req := validRequest()
	_, err := newTestServer(publisher, guard).SubmitMatchResult(newS2SContext(req.MatchId), req)
	assertCode(t, err, codes.FailedPrecondition)
	if publisher.called {
		t.Fatal("publisher should not be called")
	}
}

func TestServer_SubmitMatchResult_GuardError_Internal(t *testing.T) {
	publisher := &fakePublisher{}
	guard := newFakeGuard()
	guard.getErr = errors.New("valkey down")

	req := validRequest()
	_, err := newTestServer(publisher, guard).SubmitMatchResult(newS2SContext(req.MatchId), req)
	assertCode(t, err, codes.Internal)
}

func TestServer_SubmitMatchResult_RejectsForeignPlayer(t *testing.T) {
	publisher := &fakePublisher{}
	server := newTestServer(publisher, newFakeGuard())

	req := validRequest()
	req.Players[0].UserId = "attacker-alt-account"

	_, err := server.SubmitMatchResult(newS2SContext(req.MatchId), req)
	assertCode(t, err, codes.PermissionDenied)
	if publisher.called {
		t.Fatal("publisher should not be called")
	}
}

func TestServer_SubmitMatchResult_RejectsDoubleSubmit(t *testing.T) {
	publisher := &fakePublisher{}
	server := newTestServer(publisher, newFakeGuard())
	req := validRequest()
	ctx := newS2SContext(req.MatchId)

	if _, err := server.SubmitMatchResult(ctx, req); err != nil {
		t.Fatalf("first submit failed: %v", err)
	}

	publisher.called = false
	_, err := server.SubmitMatchResult(ctx, req)
	assertCode(t, err, codes.AlreadyExists)
	if publisher.called {
		t.Fatal("second submit must not be published")
	}
}

func TestServer_SubmitMatchResult_PublishFails_ReleasesClaim(t *testing.T) {
	publisher := &fakePublisher{err: errors.New("sqs down")}
	guard := newFakeGuard()
	server := newTestServer(publisher, guard)
	req := validRequest()
	ctx := newS2SContext(req.MatchId)

	_, err := server.SubmitMatchResult(ctx, req)
	assertCode(t, err, codes.Internal)
	if !guard.released {
		t.Fatal("claim must be released when publish fails, so the game server can retry")
	}

	// retry after the queue recovers must succeed
	publisher.err = nil
	if _, err := server.SubmitMatchResult(ctx, req); err != nil {
		t.Fatalf("retry after publish failure should succeed, got %v", err)
	}
}
