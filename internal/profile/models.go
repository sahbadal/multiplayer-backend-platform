package profile

import (
	"encoding/json"
	"time"
)

// PlayerProfile matches 'player_profiles' table
type PlayerProfile struct {
	UserID      string          `db:"user_id" json:"userId"`
	Username    string          `db:"username" json:"username"`
	AvatarData  json.RawMessage `db:"avatar_data"   json:"avatarData"`
	Level       int             `db:"level" json:"level"`
	XP          int64           `db:"xp" json:"xp"`
	Coins       int64           `db:"coins" json:"coins"`
	Gems        int             `db:"gems" json:"gems"`
	Reputation  int             `db:"reputation" json:"reputation"`
	LastLoginAt *time.Time      `db:"last_login_at" json:"lastLoginAt"`
	CreatedAt   time.Time       `db:"created_at" json:"createdAt"`
	UpdatedAt   time.Time       `db:"updated_at" json:"updatedAt"`
}

// PlayerStats matches 'player_stats' table
type PlayerStats struct {
	UserID        string          `db:"user_id" json:"userId"`
	QuestsDone    int             `db:"quests_done" json:"questsDone"`
	DistanceKM    float64         `db:"distance_km" json:"distanceKm"`
	PartiesJoined int             `db:"parties_joined" json:"partiesJoined"`
	PlacesVisited int             `db:"places_visited" json:"placesVisited"`
	PlaytimeMins  int64           `db:"playtime_mins" json:"playtimeMins"`
	LastLocation  json.RawMessage `db:"last_location" json:"lastLocation"`
	UpdatedAt     time.Time       `db:"updated_at" json:"updatedAt"`
	CasualMMR     float64         `db:"casual_mmr" json:"casualMmr"`
	RankedMMR     float64         `db:"ranked_mmr" json:"rankedMmr"`
}

// InventoryItem matches 'inventory_items' table
type InventoryItem struct {
	ID         string          `db:"id" json:"id"`
	UserID     string          `db:"user_id" json:"userId"`
	ItemID     string          `db:"item_id" json:"itemId"`
	ItemType   string          `db:"item_type" json:"itemType"`
	Metadata   json.RawMessage `db:"metadata"      json:"metadata"`
	Quantity   int             `db:"quantity" json:"quantity"`
	IsEquipped bool            `db:"is_equipped" json:"isEquipped"`
	AcquiredAt time.Time       `db:"acquired_at" json:"acquiredAt"`
}

// Friend matches 'friends' table
type Friend struct {
	UserID    string    `db:"user_id" json:"userId"`
	FriendID  string    `db:"friend_id" json:"friendId"`
	Status    string    `db:"status" json:"status"`
	CreatedAt time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}

type ProfileData struct {
	PlayerProfile
	FirstName string `db:"first_name" json:"firstName"`
	LastName  string `db:"last_name" json:"lastName"`
}

type RewardItem struct {
	ItemID   string
	ItemType string
	Quantity int
	Metadata string
}

type RewardReason string

const (
	RewardReasonMission     RewardReason = "mission"
	RewardReasonMatch       RewardReason = "match"
	RewardReasonDailyReward RewardReason = "daily_reward"
	RewardReasonAchievement RewardReason = "achievement"
	RewardReasonAdmin       RewardReason = "admin"
)

type GrantRewardRequest struct {
	XP         int64
	Coins      int64
	Gems       int
	Reputation int
	Reason     RewardReason
	Items      []RewardItem
	SourceID   string
	RewardData string
}

type RewardHistory struct {
	ID         string
	UserID     string
	Reason     RewardReason
	SourceID   string
	XP         int64
	Coins      int64
	Gems       int
	Reputation int
	RewardData json.RawMessage
	CreatedAt  time.Time
}

type ProgressionState struct {
	Level              int
	TotalXP            int64
	CurrentLevelXP     int64
	NextLevelXP        int64
	ProgressXP         int64
	RequiredXP         int64
	ProgressPercentage float64
}
