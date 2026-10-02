package social

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPlayerMatchFoundEvent_GivesEachPlayerOnlyTheirTicket(t *testing.T) {
	envelope := MatchFoundAnnouncement{
		TargetUserIDs: []string{"user-1", "user-2"},
		JoinTickets: map[string]string{
			"user-1": "ticket-1",
			"user-2": "ticket-2",
		},
		Event: MatchFoundEvent{
			MatchID:    "match-1",
			ServerAddr: "127.0.0.1:7777",
			Players:    []string{"user-1", "user-2"},
			Mode:       "casual",
			Region:     "local",
		},
	}

	ev1 := playerMatchFoundEvent(envelope, "user-1")
	ev2 := playerMatchFoundEvent(envelope, "user-2")

	if ev1.JoinTicket != "ticket-1" || ev2.JoinTicket != "ticket-2" {
		t.Fatalf("wrong tickets: user-1=%q user-2=%q", ev1.JoinTicket, ev2.JoinTicket)
	}
	if ev1.MatchID != "match-1" || ev1.ServerAddr != "127.0.0.1:7777" {
		t.Fatal("shared match fields must be copied")
	}

	// the shared envelope must not be mutated between players
	if envelope.Event.JoinTicket != "" {
		t.Fatal("envelope event must stay ticket-free")
	}

	raw, _ := json.Marshal(ev1)
	if strings.Contains(string(raw), "ticket-2") {
		t.Fatal("user-1 event must not contain user-2's ticket")
	}
	if strings.Contains(string(raw), "s2sToken") {
		t.Fatal("client event must not have an s2sToken field")
	}
}
