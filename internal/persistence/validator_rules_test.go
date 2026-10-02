package persistence

import (
	"errors"
	"testing"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/persistence"
)

// validRequest() comes from validator_test.go (match-123, casual, local, user-1).

func testLimits() RewardLimits {
	return RewardLimits{
		MaxXP:           1000,
		MaxCoins:        500,
		MaxQuests:       10,
		MaxPlaytimeMins: 60,
		MaxLootQuantity: 5,
	}
}

func testActiveMatch() *ActiveMatch {
	return &ActiveMatch{
		MatchID: "match-123",
		Mode:    "casual",
		Region:  "local",
		Players: []string{"user-1", "user-2"},
	}
}

// ---- shape validation additions ----

func TestValidateMatchResult_DuplicatePlayer(t *testing.T) {
	req := validRequest()
	req.Players = append(req.Players, &pb.PlayerResult{UserId: "user-1"})

	if err := ValidateMatchResult(req); err == nil {
		t.Fatal("expected error for duplicate user_id (double rewards)")
	}
}

func TestValidateMatchResult_InvalidLastLocationJSON(t *testing.T) {
	req := validRequest()
	req.Players[0].LastLocation = "{not json"

	if err := ValidateMatchResult(req); err == nil {
		t.Fatal("expected error for invalid last_location JSON")
	}
}

func TestValidateMatchResult_InvalidLootMetadataJSON(t *testing.T) {
	req := validRequest()
	req.Players[0].Loot[0].Metadata = "color=red"

	if err := ValidateMatchResult(req); err == nil {
		t.Fatal("expected error for invalid loot metadata JSON")
	}
}

func TestValidateMatchResult_MissingEndedAt(t *testing.T) {
	req := validRequest()
	req.EndedAt = 0

	if err := ValidateMatchResult(req); err == nil {
		t.Fatal("expected error for missing ended_at")
	}
}

func TestValidateMatchResult_EmptyOptionalJSON_IsAllowed(t *testing.T) {
	req := validRequest()
	req.Players[0].LastLocation = ""
	req.Players[0].Loot[0].Metadata = ""

	if err := ValidateMatchResult(req); err != nil {
		t.Fatalf("empty optional JSON fields should be allowed, got %v", err)
	}
}

// ---- reward limits ----

func TestValidateRewardLimits_WithinLimits(t *testing.T) {
	if err := ValidateRewardLimits(validRequest(), testLimits()); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
}

func TestValidateRewardLimits_Exceeded(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(p *pb.PlayerResult)
	}{
		{"xp", func(p *pb.PlayerResult) { p.XpEarned = 1001 }},
		{"coins", func(p *pb.PlayerResult) { p.CoinsEarned = 999999 }},
		{"quests", func(p *pb.PlayerResult) { p.QuestsDone = 11 }},
		{"playtime", func(p *pb.PlayerResult) { p.PlaytimeMins = 61 }},
		{"loot quantity", func(p *pb.PlayerResult) { p.Loot[0].Quantity = 6 }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := validRequest()
			tc.mutate(req.Players[0])

			err := ValidateRewardLimits(req, testLimits())
			if !errors.Is(err, ErrRewardLimit) {
				t.Fatalf("expected ErrRewardLimit, got %v", err)
			}
		})
	}
}

// ---- roster ----

func TestValidateRoster_SubsetOfPlayers_Allowed(t *testing.T) {
	// only user-1 reported (user-2 disconnected) — still valid
	if err := ValidateRoster(validRequest(), testActiveMatch()); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
}

func TestValidateRoster_ForeignPlayer_Rejected(t *testing.T) {
	req := validRequest()
	req.Players[0].UserId = "attacker-alt-account"

	err := ValidateRoster(req, testActiveMatch())
	if !errors.Is(err, ErrPlayerNotInMatch) {
		t.Fatalf("expected ErrPlayerNotInMatch, got %v", err)
	}
}

func TestValidateRoster_ModeMismatch_Rejected(t *testing.T) {
	req := validRequest()
	req.Mode = "ranked" // ranked gives MMR — must not be faked from a casual match

	err := ValidateRoster(req, testActiveMatch())
	if !errors.Is(err, ErrRosterMismatch) {
		t.Fatalf("expected ErrRosterMismatch, got %v", err)
	}
}

func TestValidateRoster_RegionMismatch_Rejected(t *testing.T) {
	req := validRequest()
	req.Region = "eu"

	err := ValidateRoster(req, testActiveMatch())
	if !errors.Is(err, ErrRosterMismatch) {
		t.Fatalf("expected ErrRosterMismatch, got %v", err)
	}
}
