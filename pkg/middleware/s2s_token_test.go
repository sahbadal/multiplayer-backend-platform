package middleware

import (
	"testing"
	"time"

	"github.com/sahbadal/multiplayer-backend-platform/internal/testutil"
)

// newTestS2S and testS2SKey come from grpc_s2s_auth_test.go (same package).

func TestS2SToken_IssueAndVerify(t *testing.T) {
	svc := newTestS2S(t)

	token, err := svc.Issue("match-1")
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	matchID, err := svc.Verify(token)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if matchID != "match-1" {
		t.Fatalf("expected match-1, got %q", matchID)
	}
}

func TestS2SToken_Expired_Rejected(t *testing.T) {
	svc, err := NewS2STokenService(testS2SKey, -time.Minute)
	if err != nil {
		t.Fatalf("NewS2STokenService: %v", err)
	}

	token, _ := svc.Issue("match-1")
	if _, err := svc.Verify(token); err == nil {
		t.Fatal("expected expired s2s token to be rejected")
	}
}

func TestS2SToken_WrongKey_Rejected(t *testing.T) {
	token, _ := newTestS2S(t).Issue("match-1")

	other, err := NewS2STokenService(testutil.RandomKeyHex(), time.Minute)
	if err != nil {
		t.Fatalf("NewS2STokenService: %v", err)
	}
	if _, err := other.Verify(token); err == nil {
		t.Fatal("expected token from a different key to be rejected")
	}
}

func TestJoinTicket_IssueAndVerify(t *testing.T) {
	svc := newTestS2S(t)

	ticket, err := svc.IssueJoinTicket("match-1", "user-1", time.Minute)
	if err != nil {
		t.Fatalf("IssueJoinTicket: %v", err)
	}

	matchID, userID, err := svc.VerifyJoinTicket(ticket)
	if err != nil {
		t.Fatalf("VerifyJoinTicket: %v", err)
	}
	if matchID != "match-1" || userID != "user-1" {
		t.Fatalf("expected match-1/user-1, got %q/%q", matchID, userID)
	}
}

func TestJoinTicket_Expired_Rejected(t *testing.T) {
	svc := newTestS2S(t)

	ticket, err := svc.IssueJoinTicket("match-1", "user-1", time.Millisecond)
	if err != nil {
		t.Fatalf("IssueJoinTicket: %v", err)
	}
	time.Sleep(1100 * time.Millisecond) // PASETO timestamps have second precision

	if _, _, err := svc.VerifyJoinTicket(ticket); err == nil {
		t.Fatal("expected expired join ticket to be rejected")
	}
}

func TestJoinTicket_InvalidInput(t *testing.T) {
	svc := newTestS2S(t)

	cases := []struct {
		name    string
		matchID string
		userID  string
		ttl     time.Duration
	}{
		{"empty match", "", "user-1", time.Minute},
		{"empty user", "match-1", "", time.Minute},
		{"zero ttl", "match-1", "user-1", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.IssueJoinTicket(tc.matchID, tc.userID, tc.ttl); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

// A player must never be able to use their join ticket as a game-server token.
func TestJoinTicket_CannotBeUsedAsS2SToken(t *testing.T) {
	svc := newTestS2S(t)
	ticket, _ := svc.IssueJoinTicket("match-1", "user-1", time.Minute)

	if _, err := svc.Verify(ticket); err == nil {
		t.Fatal("join ticket must be rejected by S2S Verify")
	}
}

func TestS2SToken_CannotBeUsedAsJoinTicket(t *testing.T) {
	svc := newTestS2S(t)
	token, _ := svc.Issue("match-1")

	if _, _, err := svc.VerifyJoinTicket(token); err == nil {
		t.Fatal("s2s token must be rejected by VerifyJoinTicket")
	}
}
