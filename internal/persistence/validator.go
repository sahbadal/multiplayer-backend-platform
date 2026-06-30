package persistence

import (
	"errors"
	"fmt"

	pb "github.com/sahbadal/multiplayer-backend-platform/pb/persistence"
)

const (
	MaxPlayersPerMatch = 100
	MaxLootPerPlayer   = 50
)

var (
	ErrMissingMatchID = errors.New("match_id is required")
	ErrMissingMode    = errors.New("mode is required")
	ErrMissingRegion  = errors.New("region is required")
	ErrNoPlayers      = errors.New("match must have at least one player")
	ErrTooManyPlayers = errors.New("player count exceeds maximum")
)

func ValidateMatchResult(req *pb.MatchResultRequest) error {
	if req == nil {
		return errors.New("request is required")
	}
	if req.MatchId == "" {
		return ErrMissingMatchID
	}
	if req.Mode == "" {
		return ErrMissingMode
	}
	if req.Region == "" {
		return ErrMissingRegion
	}
	if len(req.Players) == 0 {
		return ErrNoPlayers
	}
	if len(req.Players) > MaxPlayersPerMatch {
		return ErrTooManyPlayers
	}

	for i, p := range req.Players {
		if p == nil {
			return fmt.Errorf("player[%d]: player result is required", i)
		}
		if p.UserId == "" {
			return fmt.Errorf("player[%d]: user_id is required", i)
		}
		if p.XpEarned < 0 {
			return fmt.Errorf("player[%d]: xp_earned cannot be negative", i)
		}
		if p.CoinsEarned < 0 {
			return fmt.Errorf("player[%d]: coins_earned cannot be negative", i)
		}
		if p.QuestsDone < 0 {
			return fmt.Errorf("player[%d]: quests_done cannot be negative", i)
		}
		if p.DistanceKm < 0 {
			return fmt.Errorf("player[%d]: distance_km cannot be negative", i)
		}
		if p.PlaytimeMins < 0 {
			return fmt.Errorf("player[%d]: playtime_mins cannot be negative", i)
		}
		if len(p.Loot) > MaxLootPerPlayer {
			return fmt.Errorf("player[%d]: loot count exceeds maximum", i)
		}

		for j, item := range p.Loot {
			if item == nil {
				return fmt.Errorf("player[%d] loot[%d]: loot item is required", i, j)
			}

			if item.ItemId == "" {
				return fmt.Errorf("player[%d] loot[%d]: item_id is required", i, j)
			}
			if item.ItemId == "" {
				return fmt.Errorf("player[%d] loot[%d]: item_id is required", i, j)
			}
			if item.ItemType == "" {
				return fmt.Errorf("player[%d] loot[%d]: item_type is required", i, j)
			}
			if item.Quantity <= 0 {
				return fmt.Errorf("player[%d] loot[%d]: quantity must be > 0", i, j)
			}
		}
	}

	return nil
}
