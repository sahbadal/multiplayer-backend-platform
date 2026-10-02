package persistence

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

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

	ErrRewardLimit      = errors.New("reward exceeds per-match limit")
	ErrRosterMismatch   = errors.New("result does not match the active match")
	ErrPlayerNotInMatch = errors.New("player is not part of this match")
)

// RewardLimits are per-player, per-match upper bounds. A game server
// (even a compromised one) cannot grant more than this in a single match.
type RewardLimits struct {
	MaxXP           int64
	MaxCoins        int64
	MaxQuests       int32
	MaxPlaytimeMins int64
	MaxLootQuantity int32
}

// ValidateMatchResult checks the shape of the payload (required fields,
// no negatives, valid JSON) without any server-side state.
func ValidateMatchResult(req *pb.MatchResultRequest) error {
	if req == nil {
		return errors.New("request is required")
	}
	if strings.TrimSpace(req.MatchId) == "" {
		return ErrMissingMatchID
	}
	if strings.TrimSpace(req.Mode) == "" {
		return ErrMissingMode
	}
	if strings.TrimSpace(req.Region) == "" {
		return ErrMissingRegion
	}
	if req.EndedAt <= 0 {
		return errors.New("ended_at must be a positive unix timestamp")
	}
	if len(req.Players) == 0 {
		return ErrNoPlayers
	}
	if len(req.Players) > MaxPlayersPerMatch {
		return ErrTooManyPlayers
	}

	seen := make(map[string]struct{}, len(req.Players))

	for i, p := range req.Players {
		if p == nil {
			return fmt.Errorf("player[%d]: player result is required", i)
		}
		if strings.TrimSpace(p.UserId) == "" {
			return fmt.Errorf("player[%d]: user_id is required", i)
		}
		if _, dup := seen[p.UserId]; dup {
			return fmt.Errorf("player[%d]: duplicate user_id %s", i, p.UserId)
		}
		seen[p.UserId] = struct{}{}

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
		// db-sync casts last_location to jsonb — invalid JSON would fail the whole match transaction.
		if p.LastLocation != "" && !json.Valid([]byte(p.LastLocation)) {
			return fmt.Errorf("player[%d]: last_location must be valid JSON", i)
		}
		if len(p.Loot) > MaxLootPerPlayer {
			return fmt.Errorf("player[%d]: loot count exceeds maximum", i)
		}

		for j, item := range p.Loot {
			if item == nil {
				return fmt.Errorf("player[%d] loot[%d]: loot item is required", i, j)
			}
			if strings.TrimSpace(item.ItemId) == "" {
				return fmt.Errorf("player[%d] loot[%d]: item_id is required", i, j)
			}
			if strings.TrimSpace(item.ItemType) == "" {
				return fmt.Errorf("player[%d] loot[%d]: item_type is required", i, j)
			}
			if item.Quantity <= 0 {
				return fmt.Errorf("player[%d] loot[%d]: quantity must be > 0", i, j)
			}
			if item.Metadata != "" && !json.Valid([]byte(item.Metadata)) {
				return fmt.Errorf("player[%d] loot[%d]: metadata must be valid JSON", i, j)
			}
		}
	}

	return nil
}

// ValidateRewardLimits rejects results that grant more than allowed per match.
func ValidateRewardLimits(req *pb.MatchResultRequest, limits RewardLimits) error {
	for i, p := range req.Players {
		if p.XpEarned > limits.MaxXP {
			return fmt.Errorf("%w: player[%d] xp_earned %d > %d", ErrRewardLimit, i, p.XpEarned, limits.MaxXP)
		}
		if p.CoinsEarned > limits.MaxCoins {
			return fmt.Errorf("%w: player[%d] coins_earned %d > %d", ErrRewardLimit, i, p.CoinsEarned, limits.MaxCoins)
		}
		if p.QuestsDone > limits.MaxQuests {
			return fmt.Errorf("%w: player[%d] quests_done %d > %d", ErrRewardLimit, i, p.QuestsDone, limits.MaxQuests)
		}
		if p.PlaytimeMins > limits.MaxPlaytimeMins {
			return fmt.Errorf("%w: player[%d] playtime_mins %d > %d", ErrRewardLimit, i, p.PlaytimeMins, limits.MaxPlaytimeMins)
		}
		for j, item := range p.Loot {
			if item.Quantity > limits.MaxLootQuantity {
				return fmt.Errorf("%w: player[%d] loot[%d] quantity %d > %d", ErrRewardLimit, i, j, item.Quantity, limits.MaxLootQuantity)
			}
		}
	}
	return nil
}

// ValidateRoster checks the result against what the matchmaker actually created:
// same mode/region, and every reported player really was in the match.
// A subset is allowed (players can disconnect), outsiders are not.
func ValidateRoster(req *pb.MatchResultRequest, active *ActiveMatch) error {
	if active == nil {
		return ErrMatchNotActive
	}
	if req.Mode != active.Mode {
		return fmt.Errorf("%w: mode %q, expected %q", ErrRosterMismatch, req.Mode, active.Mode)
	}
	if req.Region != active.Region {
		return fmt.Errorf("%w: region %q, expected %q", ErrRosterMismatch, req.Region, active.Region)
	}

	roster := make(map[string]struct{}, len(active.Players))
	for _, id := range active.Players {
		roster[id] = struct{}{}
	}

	for i, p := range req.Players {
		if _, ok := roster[p.UserId]; !ok {
			return fmt.Errorf("%w: player[%d] %s", ErrPlayerNotInMatch, i, p.UserId)
		}
	}
	return nil
}
