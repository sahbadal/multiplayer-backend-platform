package matchmaker

import (
	"context"
	"testing"
)

func solo(id string, score, wait float64) matchedEntry {
	e := NewSoloQueueEntry(id)
	member, _ := e.MarshalMember()
	return matchedEntry{Entry: e, Member: member, Score: score, WaitSeconds: wait}
}

func party(leader, partyID string, ids []string, score, wait float64) matchedEntry {
	e := NewPartyQueueEntry(leader, partyID, ids)
	member, _ := e.MarshalMember()
	return matchedEntry{Entry: e, Member: member, Score: score, WaitSeconds: wait}
}

func fixedWindow(diff float64) func(float64) float64 {
	return func(float64) float64 { return diff }
}

func pickedPlayers(picked []matchedEntry) map[string]int {
	out := map[string]int{}
	for _, p := range picked {
		for _, id := range p.Entry.PlayerIDs {
			out[id]++
		}
	}
	return out
}

func TestSelectMatch_OutlierDoesNotBlockQueue(t *testing.T) {
	entries := []matchedEntry{
		solo("low", 500, 0),
		solo("b", 1500, 0),
		solo("c", 1550, 0),
	}

	picked := selectMatch(entries, 2, fixedWindow(100))

	players := pickedPlayers(picked)
	if len(players) != 2 || players["b"] != 1 || players["c"] != 1 {
		t.Fatalf("expected b and c to match, got %v", players)
	}
}

func TestSelectMatch_LongWaitWidensWindow(t *testing.T) {
	window := func(wait float64) float64 { return 100 + 10*wait }

	fresh := []matchedEntry{solo("a", 1000, 0), solo("b", 1400, 0)}
	if picked := selectMatch(fresh, 2, window); picked != nil {
		t.Fatal("400 MMR gap must not match right away")
	}

	waited := []matchedEntry{solo("a", 1000, 60), solo("b", 1400, 0)}
	if picked := selectMatch(waited, 2, window); picked == nil {
		t.Fatal("after 60s the window (700) must allow a 400 MMR gap")
	}
}

func TestSelectMatch_LongestWaitingAnchorGoesFirst(t *testing.T) {
	// "old" has waited longest and can match either neighbour;
	// it must be in the match instead of the two fresh players pairing up.
	entries := []matchedEntry{
		solo("fresh1", 1000, 0),
		solo("old", 1050, 120),
		solo("fresh2", 1010, 0),
	}

	picked := selectMatch(entries, 2, fixedWindow(100))

	if pickedPlayers(picked)["old"] != 1 {
		t.Fatalf("longest-waiting player must be matched first, got %v", pickedPlayers(picked))
	}
}

func TestSelectMatch_FillsExactTeamSizeWithParties(t *testing.T) {
	entries := []matchedEntry{
		party("p1", "party-1", []string{"p1", "p2", "p3"}, 1200, 0),
		solo("s1", 1210, 0),
		solo("s2", 1220, 0),
	}

	picked := selectMatch(entries, 4, fixedWindow(100))

	players := pickedPlayers(picked)
	if len(players) != 4 {
		t.Fatalf("expected exactly 4 players, got %v", players)
	}
	if players["p1"] != 1 || players["p2"] != 1 || players["p3"] != 1 {
		t.Fatalf("party must stay together, got %v", players)
	}
}

func TestSelectMatch_SamePlayerNeverPickedTwice(t *testing.T) {
	entries := []matchedEntry{
		solo("u1", 1200, 0),
		party("u1", "party-1", []string{"u1", "u2"}, 1200, 0),
		solo("u3", 1200, 0),
	}

	picked := selectMatch(entries, 3, fixedWindow(100))

	for id, n := range pickedPlayers(picked) {
		if n > 1 {
			t.Fatalf("player %s picked %d times", id, n)
		}
	}
}

func TestClaimEntries_TakenEntry_AbandonsAndRestores(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})
	key := KeyMatchQueue("casual", "local")

	a := solo("a", 1200, 0)
	b := solo("b", 1210, 0)
	_ = store.ZAdd(ctx, key, a.Score, a.Member)
	// b is NOT in the queue: another matchmaker instance already took it

	if svc.claimEntries(ctx, key, []matchedEntry{a, b}) {
		t.Fatal("claim must fail when an entry is already gone")
	}
	if score, ok := store.zsets[key][a.Member]; !ok || score != 1200 {
		t.Fatal("entries we did claim must be put back with their score")
	}
}

func TestTryMatch_TracksAndClearsWaitTime(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})
	queueTwoPlayers(t, svc)

	sinceKey := KeyQueueSince("casual", "local")
	if len(store.zsets[sinceKey]) != 2 {
		t.Fatalf("expected join time tracked for 2 entries, got %d", len(store.zsets[sinceKey]))
	}

	svc.tryMatch(ctx, "casual", "local")

	if len(store.published) != 1 {
		t.Fatalf("expected a match, got %d published events", len(store.published))
	}
	if len(store.zsets[sinceKey]) != 0 {
		t.Fatal("join times must be cleared for matched entries")
	}
}

func TestLeaveQueue_ClearsWaitTime(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})

	_, _, _ = svc.JoinQueue(ctx, "user-1", "casual", "local", 1200, "", nil)
	if err := svc.LeaveQueue(ctx, "user-1", "casual", "local", "", nil); err != nil {
		t.Fatalf("LeaveQueue: %v", err)
	}

	if len(store.zsets[KeyQueueSince("casual", "local")]) != 0 {
		t.Fatal("join time must be removed when the player leaves")
	}
}
