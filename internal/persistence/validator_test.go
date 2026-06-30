package persistence

import (
	"testing"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/persistence"
)

func validRequest() *pb.MatchResultRequest {
	return &pb.MatchResultRequest{
		MatchId: "match-123",
		Mode:    "casual",
		Region:  "local",
		EndedAt: 1782790000,
		Players: []*pb.PlayerResult{
			{
				UserId:       "user-1",
				XpEarned:     100,
				CoinsEarned:  50,
				QuestsDone:   1,
				DistanceKm:   2.5,
				PlaytimeMins: 10,
				LastLocation: `{"x":0,"y":0,"z":0}`,
				Winner:       true,
				Loot: []*pb.LootItem{
					{
						ItemId:   "coin_pack",
						ItemType: "currency",
						Metadata: "{}",
						Quantity: 1,
					},
				},
			},
		},
	}
}

func TestValidateMatchResult_Valid(t *testing.T) {
	if err := ValidateMatchResult(validRequest()); err != nil {
		t.Fatalf("expected valid request, got error: %v", err)
	}
}

func TestValidateMatchResult_MissingMatchID(t *testing.T) {
	req := validRequest()
	req.MatchId = ""

	if err := ValidateMatchResult(req); err == nil {
		t.Fatal("expected error for missing match_id")
	}
}

func TestValidateMatchResult_MissingMode(t *testing.T) {
	req := validRequest()
	req.Mode = ""

	if err := ValidateMatchResult(req); err == nil {
		t.Fatal("expected error for missing mode")
	}
}

func TestValidateMatchResult_MissingRegion(t *testing.T) {
	req := validRequest()
	req.Region = ""

	if err := ValidateMatchResult(req); err == nil {
		t.Fatal("expected error for missing region")
	}
}

func TestValidateMatchResult_NoPlayers(t *testing.T) {
	req := validRequest()
	req.Players = nil

	if err := ValidateMatchResult(req); err == nil {
		t.Fatal("expected error for no players")
	}
}

func TestValidateMatchResult_NegativeXP(t *testing.T) {
	req := validRequest()
	req.Players[0].XpEarned = -1

	if err := ValidateMatchResult(req); err == nil {
		t.Fatal("expected error for negative xp")
	}
}

func TestValidateMatchResult_NegativeCoins(t *testing.T) {
	req := validRequest()
	req.Players[0].CoinsEarned = -1

	if err := ValidateMatchResult(req); err == nil {
		t.Fatal("expected error for negative coins")
	}
}

func TestValidateMatchResult_LootMissingItemID(t *testing.T) {
	req := validRequest()
	req.Players[0].Loot[0].ItemId = ""

	if err := ValidateMatchResult(req); err == nil {
		t.Fatal("expected error for missing loot item id")
	}
}

func TestValidateMatchResult_NilPlayer(t *testing.T) {
	req := validRequest()
	req.Players[0] = nil

	if err := ValidateMatchResult(req); err == nil {
		t.Fatal("expected error for nil player")
	}
}

func TestValidateMatchResult_NilLootItem(t *testing.T) {
	req := validRequest()
	req.Players[0].Loot = []*pb.LootItem{nil}

	if err := ValidateMatchResult(req); err == nil {
		t.Fatal("expected error for nil loot item")
	}
}
