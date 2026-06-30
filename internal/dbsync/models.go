package dbsync

type MatchResult struct {
	MatchID string         `json:"match_id"`
	Mode    string         `json:"mode"`
	Region  string         `json:"region"`
	EndedAt int64          `json:"ended_at"`
	Players []PlayerResult `json:"players"`
}

type PlayerResult struct {
	UserID      string `json:"user_id"`
	XPEarned    int64  `json:"xp_earned"`
	CoinsEarned int64  `json:"coins_earned"`

	QuestsDone   int32   `json:"quests_done"`
	DistanceKM   float64 `json:"distance_km"`
	PlaytimeMins int64   `json:"playtime_mins"`
	LastLocation string  `json:"last_location"`

	Winner bool       `json:"winner"`
	Loot   []LootItem `json:"loot"`
}

type LootItem struct {
	ItemID   string `json:"item_id"`
	ItemType string `json:"item_type"`
	Metadata string `json:"metadata"`
	Quantity int32  `json:"quantity"`
}
