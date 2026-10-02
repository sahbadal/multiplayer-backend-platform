package matchmaker

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeTicketIssuer struct {
	fail bool
}

func (f *fakeTicketIssuer) IssueJoinTicket(matchID, userID string, ttl time.Duration) (string, error) {
	if f.fail {
		return "", errors.New("ticket issue failed")
	}
	return "ticket:" + matchID + ":" + userID, nil
}

func queueTwoPlayers(t *testing.T, svc *MatchmakingService) {
	t.Helper()
	ctx := context.Background()
	if _, _, err := svc.JoinQueue(ctx, "user-1", "casual", "local", 1200, "", nil); err != nil {
		t.Fatalf("JoinQueue user-1: %v", err)
	}
	if _, _, err := svc.JoinQueue(ctx, "user-2", "casual", "local", 1250, "", nil); err != nil {
		t.Fatalf("JoinQueue user-2: %v", err)
	}
}

func TestTryMatch_PublishedEvent_HasNoS2SToken(t *testing.T) {
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})
	queueTwoPlayers(t, svc)

	svc.tryMatch(context.Background(), "casual", "local")

	if len(store.published) != 1 {
		t.Fatalf("expected 1 published event, got %d", len(store.published))
	}

	// fakeProvisioner returns S2SToken "test-token" — it must not leak.
	raw := store.published[0]
	if strings.Contains(raw, "s2sToken") || strings.Contains(raw, "test-token") {
		t.Fatalf("published announcement must not contain the s2s token: %s", raw)
	}
}

func TestTryMatch_PublishesOneJoinTicketPerPlayer(t *testing.T) {
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})
	queueTwoPlayers(t, svc)

	svc.tryMatch(context.Background(), "casual", "local")

	if len(store.published) != 1 {
		t.Fatalf("expected 1 published event, got %d", len(store.published))
	}

	var envelope matchAnnouncement
	if err := json.Unmarshal([]byte(store.published[0]), &envelope); err != nil {
		t.Fatalf("invalid published JSON: %v", err)
	}

	if len(envelope.JoinTickets) != 2 {
		t.Fatalf("expected 2 join tickets, got %d", len(envelope.JoinTickets))
	}
	for _, userID := range []string{"user-1", "user-2"} {
		want := "ticket:" + envelope.Event.MatchID + ":" + userID
		if got := envelope.JoinTickets[userID]; got != want {
			t.Fatalf("ticket for %s: want %q, got %q", userID, want, got)
		}
	}
	if envelope.Event.JoinTicket != "" {
		t.Fatal("shared event must not carry a ticket; tickets are per player")
	}
}

func TestTryMatch_TicketFailure_DeprovisionsAndRequeues(t *testing.T) {
	store := newFakeStore()
	prov := &fakeProvisioner{}
	svc := testService(store, prov)
	svc.tickets = &fakeTicketIssuer{fail: true}
	queueTwoPlayers(t, svc)

	svc.tryMatch(context.Background(), "casual", "local")

	if len(store.published) != 0 {
		t.Fatal("no match event should be published when tickets fail")
	}
	if prov.deprovisionedServerID != "server-1" {
		t.Fatalf("expected server-1 to be deprovisioned, got %q", prov.deprovisionedServerID)
	}
	if n := len(store.zsets[KeyMatchQueue("casual", "local")]); n != 2 {
		t.Fatalf("expected both players requeued, got %d entries", n)
	}
	for key := range store.values {
		if strings.HasPrefix(key, "match:server:") {
			t.Fatalf("active server record must not exist after ticket failure: %s", key)
		}
	}
}
