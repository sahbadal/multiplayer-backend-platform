package matchmaker

import (
	"context"
	"testing"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/matchmaker"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGRPCJoinQueue_UnknownRegion_InvalidArgument(t *testing.T) {
	server := NewGRPCServer(testService(newFakeStore(), &fakeProvisioner{}), testCatalog(t))

	_, err := server.JoinQueue(context.Background(), &pb.JoinQueueRequest{
		UserId: "user-1", Mode: "casual", Region: "mars", SkillRating: 1000,
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected InvalidArgument, got %v", err)
	}
}

func TestGRPCJoinQueue_UnknownMode_InvalidArgument(t *testing.T) {
	server := NewGRPCServer(testService(newFakeStore(), &fakeProvisioner{}), testCatalog(t))

	_, err := server.JoinQueue(context.Background(), &pb.JoinQueueRequest{
		UserId: "user-1", Mode: "battle-royale", Region: "asia", SkillRating: 1000,
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected InvalidArgument, got %v", err)
	}
}

func TestGRPCJoinQueue_EmptyRegion_UsesDefaultAndReturnsIt(t *testing.T) {
	store := newFakeStore()
	server := NewGRPCServer(testService(store, &fakeProvisioner{}), testCatalog(t))

	resp, err := server.JoinQueue(context.Background(), &pb.JoinQueueRequest{
		UserId: "user-1", Mode: "casual", SkillRating: 1000,
	})
	if err != nil {
		t.Fatalf("JoinQueue: %v", err)
	}
	if resp.Region != "local" {
		t.Fatalf("expected resolved region local, got %q", resp.Region)
	}
	if n := len(store.zsets[KeyMatchQueue("casual", "local")]); n != 1 {
		t.Fatalf("expected player in casual:local queue, got %d", n)
	}
}

// The original bug: a non-default region queue was never processed.
func TestTryMatch_NonDefaultRegion_Matches(t *testing.T) {
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})
	server := NewGRPCServer(svc, testCatalog(t))
	ctx := context.Background()

	for _, id := range []string{"user-1", "user-2"} {
		if _, err := server.JoinQueue(ctx, &pb.JoinQueueRequest{
			UserId: id, Mode: "casual", Region: "asia", SkillRating: 1200,
		}); err != nil {
			t.Fatalf("JoinQueue %s: %v", id, err)
		}
	}

	svc.tryMatch(ctx, "casual", "asia")

	if len(store.published) != 1 {
		t.Fatalf("expected a match in casual:asia, got %d published events", len(store.published))
	}
}

func TestLeaveAllQueues_RemovesFromEveryRegion(t *testing.T) {
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})
	server := NewGRPCServer(svc, testCatalog(t))
	ctx := context.Background()

	// stale entries in two different regions (e.g. joined, disconnected, rejoined elsewhere)
	if _, _, err := svc.JoinQueue(ctx, "user-1", "casual", "local", 1000, "", nil); err != nil {
		t.Fatalf("JoinQueue local: %v", err)
	}
	if _, _, err := svc.JoinQueue(ctx, "user-1", "ranked", "asia", 1000, "", nil); err != nil {
		t.Fatalf("JoinQueue asia: %v", err)
	}

	resp, err := server.LeaveAllQueues(ctx, &pb.LeaveAllQueuesRequest{UserId: "user-1"})
	if err != nil {
		t.Fatalf("LeaveAllQueues: %v", err)
	}
	if resp.QueuesLeft != 2 {
		t.Fatalf("expected to leave 2 queues, left %d", resp.QueuesLeft)
	}
	if len(store.zsets[KeyMatchQueue("casual", "local")]) != 0 || len(store.zsets[KeyMatchQueue("ranked", "asia")]) != 0 {
		t.Fatal("user must be removed from all regions")
	}
}
