package matchmaker

import (
	"context"
	"testing"
	"time"

	"github.com/sahbadal/multiplayer-backend-platform/internal/testutil"
	pb "github.com/sahbadal/multiplayer-backend-platform/pb/matchmaker"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/middleware"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ticketFixture struct {
	server *GRPCServer
	store  *fakeStore
	tokens *middleware.S2STokenService
}

func newTicketFixture(t *testing.T) ticketFixture {
	t.Helper()
	tokens, err := middleware.NewS2STokenService(testutil.RandomKeyHex(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	store := newFakeStore()
	server := NewGRPCServer(testService(store, &fakeProvisioner{}), testCatalog(t)).WithTicketVerifier(tokens)
	storeActiveServer(t, store, "match-1", []string{"u1", "u2"})
	return ticketFixture{server: server, store: store, tokens: tokens}
}

// asGameServer is the context the S2S interceptor builds for match matchID.
func asGameServer(matchID string) context.Context {
	return context.WithValue(context.Background(), middleware.S2SMatchIDKey, matchID)
}

func (f ticketFixture) ticket(t *testing.T, matchID, userID string) string {
	t.Helper()
	ticket, err := f.tokens.IssueJoinTicket(matchID, userID, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return ticket
}

func TestVerifyJoinTicket_Valid(t *testing.T) {
	f := newTicketFixture(t)

	resp, err := f.server.VerifyJoinTicket(asGameServer("match-1"),
		&pb.VerifyJoinTicketRequest{JoinTicket: f.ticket(t, "match-1", "u2")})
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if resp.UserId != "u2" || resp.MatchId != "match-1" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestVerifyJoinTicket_OtherMatch_PermissionDenied(t *testing.T) {
	f := newTicketFixture(t)

	_, err := f.server.VerifyJoinTicket(asGameServer("match-1"),
		&pb.VerifyJoinTicketRequest{JoinTicket: f.ticket(t, "match-2", "u1")})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("expected PermissionDenied, got %v", err)
	}
}

func TestVerifyJoinTicket_NotOnRoster_PermissionDenied(t *testing.T) {
	f := newTicketFixture(t)

	_, err := f.server.VerifyJoinTicket(asGameServer("match-1"),
		&pb.VerifyJoinTicketRequest{JoinTicket: f.ticket(t, "match-1", "intruder")})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("expected PermissionDenied, got %v", err)
	}
}

func TestVerifyJoinTicket_MatchEnded_FailedPrecondition(t *testing.T) {
	f := newTicketFixture(t)
	ticket := f.ticket(t, "match-1", "u1")
	_ = f.store.Delete(context.Background(), KeyActiveServer("match-1"))

	_, err := f.server.VerifyJoinTicket(asGameServer("match-1"),
		&pb.VerifyJoinTicketRequest{JoinTicket: ticket})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("expected FailedPrecondition, got %v", err)
	}
}

func TestVerifyJoinTicket_Garbage_Unauthenticated(t *testing.T) {
	f := newTicketFixture(t)

	_, err := f.server.VerifyJoinTicket(asGameServer("match-1"),
		&pb.VerifyJoinTicketRequest{JoinTicket: "not-a-ticket"})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("expected Unauthenticated, got %v", err)
	}
}

func TestVerifyJoinTicket_NoS2SContext_Unauthenticated(t *testing.T) {
	f := newTicketFixture(t)

	_, err := f.server.VerifyJoinTicket(context.Background(),
		&pb.VerifyJoinTicketRequest{JoinTicket: f.ticket(t, "match-1", "u1")})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("expected Unauthenticated, got %v", err)
	}
}
