package profile

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

var usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9_]{3,20}$`)

func ValidateUsername(username string) error {
	username = strings.TrimSpace(username)

	if username == "" {
		return errors.New("username is required")
	}

	if !usernameRegex.MatchString(username) {
		return errors.New("username must be 3-20 characters and contain only letters, numbers or underscore")
	}

	return nil
}

func ValidateAvatarData(raw string) error {
	raw = strings.TrimSpace(raw)

	if raw == "" {
		return errors.New("avatar_data is required")
	}

	if !json.Valid([]byte(raw)) {
		return ErrInvalidAvatar
	}

	return nil
}

func ValidateReward(req GrantRewardRequest) error {

	if err := ValidateRewardReason(req.Reason); err != nil {
		return err
	}

	if strings.TrimSpace(req.SourceID) == "" {
		return errors.New("source_id is required")
	}

	if req.RewardData != "" && !json.Valid([]byte(req.RewardData)) {
		return errors.New("invalid reward data")
	}

	if req.XP < 0 {
		return errors.New("xp cannot be negative")
	}

	if req.Coins < 0 {
		return errors.New("coins cannot be negative")
	}

	if req.Gems < 0 {
		return errors.New("gems cannot be negative")
	}

	if req.Reputation < 0 {
		return errors.New("reputation cannot be negative")
	}

	for _, item := range req.Items {

		if strings.TrimSpace(item.ItemID) == "" {
			return errors.New("item_id is required")
		}

		if strings.TrimSpace(item.ItemType) == "" {
			return errors.New("item_type is required")
		}

		if item.Quantity <= 0 {
			return errors.New("item quantity must be greater than zero")
		}

		if item.Metadata != "" && !json.Valid([]byte(item.Metadata)) {
			return errors.New("invalid item metadata")
		}
	}

	return nil
}

func ValidateRewardReason(reason RewardReason) error {
	switch reason {
	case RewardReasonMission,
		RewardReasonMatch,
		RewardReasonDailyReward,
		RewardReasonAchievement,
		RewardReasonAdmin:
		return nil
	default:
		return errors.New("invalid reward reason")
	}
}
