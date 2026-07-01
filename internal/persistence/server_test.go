package persistence

import (
	"context"
	"errors"
	"testing"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/persistence"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/middleware"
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

func newS2SContext(matchID string) context.Context {
	return context.WithValue(
		context.Background(),
		middleware.S2SMatchIDKey,
		matchID,
	)
}

func TestServer_SubmitMatchResult_AcceptsValidPayload(t *testing.T) {
	publisher := &fakePublisher{}
	server := NewServer(publisher)

	req := validRequest()
	ctx := newS2SContext(req.MatchId)

	res, err := server.SubmitMatchResult(ctx, req)
	if err != nil {
		t.Fatalf("SubmitMatchResult failed: %v", err)
	}

	if !res.Accepted {
		t.Fatal("expected accepted=true")
	}
	if res.MatchId != "match-123" {
		t.Fatalf("expected match_id match-123, got %s", res.MatchId)
	}
	if !publisher.called {
		t.Fatal("expected publisher to be called")
	}
}

func TestServer_SubmitMatchResult_RejectsInvalidPayload(t *testing.T) {
	publisher := &fakePublisher{}
	server := NewServer(publisher)

	req := validRequest()
	req.MatchId = ""
	ctx := newS2SContext(req.MatchId)

	_, err := server.SubmitMatchResult(ctx, req)
	if err == nil {
		t.Fatal("expected error")
	}
	if publisher.called {
		t.Fatal("publisher should not be called for invalid payload")
	}
}

func TestServer_SubmitMatchResult_ReturnsErrorWhenPublishFails(t *testing.T) {
	publisher := &fakePublisher{err: errors.New("publish failed")}
	server := NewServer(publisher)

	req := validRequest()
	ctx := newS2SContext(req.MatchId)

	_, err := server.SubmitMatchResult(ctx, req)
	if err == nil {
		t.Fatal("expected publish error")
	}
	if !publisher.called {
		t.Fatal("expected publisher to be called")
	}
}

func TestServer_SubmitMatchResult_RejectsMissingS2SContext(t *testing.T) {
	publisher := &fakePublisher{}
	server := NewServer(publisher)

	_, err := server.SubmitMatchResult(context.Background(), validRequest())
	if err == nil {
		t.Fatal("expected error for missing s2s context")
	}
	if publisher.called {
		t.Fatal("publisher should not be called without s2s context")
	}
}

func TestServer_SubmitMatchResult_RejectsMatchIDMismatch(t *testing.T) {
	publisher := &fakePublisher{}
	server := NewServer(publisher)

	req := validRequest()
	ctx := newS2SContext("different-match-id")

	_, err := server.SubmitMatchResult(ctx, req)
	if err == nil {
		t.Fatal("expected error for match_id mismatch")
	}
	if publisher.called {
		t.Fatal("publisher should not be called for match_id mismatch")
	}
}
