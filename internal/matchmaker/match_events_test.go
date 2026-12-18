package matchmaker

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"
)

func storeActiveServer(t *testing.T, store *fakeStore, matchID string, players []string) {
	t.Helper()
	handle := &ServerHandle{
		ServerID: "server-1",
		Provider: ProviderLocal,
		IP:       "127.0.0.1",
		Port:     7777,
		S2SToken: "token",
	}
	server, err := NewActiveGameServer(matchID, "casual", "local", players, handle)
	if err != nil {
		t.Fatal(err)
	}
	data, err := server.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Set(context.Background(), KeyActiveServer(matchID), string(data), time.Minute); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveActiveGameServer_PublishesMatchEnded(t *testing.T) {
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})
	storeActiveServer(t, store, "match-1", []string{"u1", "u2"})

	if err := svc.RemoveActiveGameServer(context.Background(), "match-1"); err != nil {
		t.Fatalf("RemoveActiveGameServer: %v", err)
	}

	if len(store.published) != 1 {
		t.Fatalf("expected 1 published event, got %d", len(store.published))
	}

	var envelope matchEndedAnnouncement
	if err := json.Unmarshal([]byte(store.published[0]), &envelope); err != nil {
		t.Fatalf("invalid published JSON: %v", err)
	}

	if envelope.Type != AnnouncementMatchEnded {
		t.Fatalf("expected type %q, got %q", AnnouncementMatchEnded, envelope.Type)
	}
	if !slices.Equal(envelope.TargetUserIDs, []string{"u1", "u2"}) {
		t.Fatalf("expected targets [u1 u2], got %v", envelope.TargetUserIDs)
	}
	if envelope.Event.MatchID != "match-1" || envelope.Event.Mode != "casual" || envelope.Event.Region != "local" {
		t.Fatalf("unexpected event payload: %+v", envelope.Event)
	}
}

func TestRemoveActiveGameServer_NotFound_PublishesNothing(t *testing.T) {
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})

	_ = svc.RemoveActiveGameServer(context.Background(), "missing-match")

	if len(store.published) != 0 {
		t.Fatalf("no event expected for an unknown match, got %d", len(store.published))
	}
}

func TestTryMatch_AnnouncementHasMatchFoundType(t *testing.T) {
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
	if envelope.Type != AnnouncementMatchFound {
		t.Fatalf("expected type %q, got %q", AnnouncementMatchFound, envelope.Type)
	}
}
