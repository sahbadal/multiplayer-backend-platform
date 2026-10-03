package matchmaker

import (
	"context"
	"testing"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/matchmaker"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/middleware"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Uses fakeStore, fakeProvisioner and testService from queue_test.go (same package).

const endMatchTestID = "match-1"

// seedEndMatchServer stores an active game server record for endMatchTestID.
func seedEndMatchServer(t *testing.T, store *fakeStore) {
	t.Helper()

	server, err := NewActiveGameServer(
		endMatchTestID,
		"casual",
		"local",
		[]string{"user-1", "user-2"},
		&ServerHandle{
			ServerID: "server-1",
			Provider: ProviderLocal,
			IP:       "127.0.0.1",
			Port:     7777,
			S2SToken: "test-token",
		},
	)
	if err != nil {
		t.Fatalf("NewActiveGameServer: %v", err)
	}

	data, err := server.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	store.values[KeyActiveServer(endMatchTestID)] = string(data)
}

// s2sCtx simulates what the S2S interceptor puts in the context after a valid token.
func s2sCtx(matchID string) context.Context {
	return context.WithValue(context.Background(), middleware.S2SMatchIDKey, matchID)
}

func TestGRPCEndMatch_MissingS2SMatchID_Unauthenticated(t *testing.T) {
	store := newFakeStore()
	server := NewGRPCServer(testService(store, &fakeProvisioner{}), testCatalog(t))

	_, err := server.EndMatch(context.Background(), &pb.EndMatchRequest{MatchId: endMatchTestID})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("expected Unauthenticated, got %v", err)
	}
}

func TestGRPCEndMatch_MatchIDMismatch_PermissionDenied(t *testing.T) {
	store := newFakeStore()
	seedEndMatchServer(t, store)
	prov := &fakeProvisioner{}
	server := NewGRPCServer(testService(store, prov), testCatalog(t))

	_, err := server.EndMatch(s2sCtx("other-match"), &pb.EndMatchRequest{MatchId: endMatchTestID})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("expected PermissionDenied, got %v", err)
	}
	if prov.deprovisionedServerID != "" {
		t.Fatal("server must not be deprovisioned on match_id mismatch")
	}
	if _, ok := store.values[KeyActiveServer(endMatchTestID)]; !ok {
		t.Fatal("active server record must stay on match_id mismatch")
	}
}

func TestGRPCEndMatch_AlreadyRemoved_Idempotent(t *testing.T) {
	store := newFakeStore() // nothing seeded
	server := NewGRPCServer(testService(store, &fakeProvisioner{}), testCatalog(t))

	resp, err := server.EndMatch(s2sCtx(endMatchTestID), &pb.EndMatchRequest{MatchId: endMatchTestID})
	if err != nil {
		t.Fatalf("expected no error for already removed match, got %v", err)
	}
	if !resp.Removed {
		t.Fatal("expected Removed=true for already removed match")
	}
}

func TestGRPCEndMatch_HappyPath_DeprovisionsAndDeletes(t *testing.T) {
	store := newFakeStore()
	seedEndMatchServer(t, store)
	prov := &fakeProvisioner{}
	server := NewGRPCServer(testService(store, prov), testCatalog(t))

	resp, err := server.EndMatch(s2sCtx(endMatchTestID), &pb.EndMatchRequest{MatchId: endMatchTestID})
	if err != nil {
		t.Fatalf("EndMatch failed: %v", err)
	}
	if !resp.Removed {
		t.Fatal("expected Removed=true")
	}
	if prov.deprovisionedServerID != "server-1" {
		t.Fatalf("expected server-1 deprovisioned, got %q", prov.deprovisionedServerID)
	}
	if _, ok := store.values[KeyActiveServer(endMatchTestID)]; ok {
		t.Fatal("active server record should be deleted")
	}
}

func TestGRPCEndMatch_DeprovisionFails_Internal_KeepsRecord(t *testing.T) {
	store := newFakeStore()
	seedEndMatchServer(t, store)
	server := NewGRPCServer(testService(store, &fakeProvisioner{fail: true}), testCatalog(t))

	_, err := server.EndMatch(s2sCtx(endMatchTestID), &pb.EndMatchRequest{MatchId: endMatchTestID})
	if status.Code(err) != codes.Internal {
		t.Fatalf("expected Internal, got %v", err)
	}
	// record must stay so the game server (or a reaper job) can retry
	if _, ok := store.values[KeyActiveServer(endMatchTestID)]; !ok {
		t.Fatal("active server record must not be deleted when deprovision fails")
	}
}
