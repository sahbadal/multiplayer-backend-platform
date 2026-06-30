package persistence

import (
	"context"
	"errors"
	"testing"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/persistence"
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

func TestServer_SubmitMatchResult_AcceptsValidPayload(t *testing.T) {
	publisher := &fakePublisher{}
	server := NewServer(publisher)

	res, err := server.SubmitMatchResult(context.Background(), validRequest())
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

	_, err := server.SubmitMatchResult(context.Background(), req)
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

	_, err := server.SubmitMatchResult(context.Background(), validRequest())
	if err == nil {
		t.Fatal("expected publish error")
	}
	if !publisher.called {
		t.Fatal("expected publisher to be called")
	}
}
