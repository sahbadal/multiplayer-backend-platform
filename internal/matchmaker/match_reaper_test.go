package matchmaker

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestTryMatch_TracksActiveMatch(t *testing.T) {
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})
	queueTwoPlayers(t, svc)

	svc.tryMatch(context.Background(), "casual", "local")

	if len(store.zsets[KeyActiveMatches()]) != 1 {
		t.Fatalf("expected 1 tracked match, got %d", len(store.zsets[KeyActiveMatches()]))
	}
}

func TestRemoveActiveGameServer_UntracksMatch(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})
	storeActiveServer(t, store, "match-1", []string{"u1", "u2"})
	_ = store.ZAdd(ctx, KeyActiveMatches(), 1000, "match-1")

	if err := svc.RemoveActiveGameServer(ctx, "match-1"); err != nil {
		t.Fatalf("RemoveActiveGameServer: %v", err)
	}
	if len(store.zsets[KeyActiveMatches()]) != 0 {
		t.Fatal("ended match must be untracked")
	}
}

func TestReaper_EndsStaleMatch(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})
	svc.cfg.MatchMaxDuration = 30 * time.Minute
	storeActiveServer(t, store, "match-1", []string{"u1", "u2"})
	_ = store.ZAdd(ctx, KeyActiveMatches(), 1000, "match-1")

	ended := svc.reapStaleMatches(ctx, 1000+31*60)

	if ended != 1 {
		t.Fatalf("expected 1 match ended, got %d", ended)
	}
	if _, err := store.Get(ctx, KeyActiveServer("match-1")); err == nil {
		t.Fatal("server record must be deleted")
	}
	if len(store.zsets[KeyActiveMatches()]) != 0 {
		t.Fatal("reaped match must be untracked")
	}
	if len(store.published) != 1 {
		t.Fatalf("expected match.ended to be published, got %d events", len(store.published))
	}
	var envelope matchEndedAnnouncement
	if err := json.Unmarshal([]byte(store.published[0]), &envelope); err != nil || envelope.Type != AnnouncementMatchEnded {
		t.Fatalf("expected a match.ended announcement, got %s", store.published[0])
	}
}

func TestReaper_LeavesRunningMatchAlone(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})
	svc.cfg.MatchMaxDuration = 30 * time.Minute
	storeActiveServer(t, store, "match-1", []string{"u1", "u2"})
	_ = store.ZAdd(ctx, KeyActiveMatches(), 1000, "match-1")

	if ended := svc.reapStaleMatches(ctx, 1000+5*60); ended != 0 {
		t.Fatalf("a 5 minute old match must not be ended, got %d", ended)
	}
	if _, err := store.Get(ctx, KeyActiveServer("match-1")); err != nil {
		t.Fatal("running match record must stay")
	}
	if len(store.zsets[KeyActiveMatches()]) != 1 {
		t.Fatal("running match must stay tracked")
	}
}

func TestReaper_MissingRecord_JustUntracks(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})
	svc.cfg.MatchMaxDuration = 30 * time.Minute
	_ = store.ZAdd(ctx, KeyActiveMatches(), 1000, "gone-match")

	if ended := svc.reapStaleMatches(ctx, 1000+31*60); ended != 0 {
		t.Fatalf("nothing to end, got %d", ended)
	}
	if len(store.zsets[KeyActiveMatches()]) != 0 {
		t.Fatal("stale entry without a record must be untracked")
	}
	if len(store.published) != 0 {
		t.Fatal("no event expected for a match without a record")
	}
}
