package profile

// InitStateResponse bundles
type InitStateResponse struct {
	Profile   ProfileData     `json:"profile"`
	Stats     PlayerStats     `json:"stats"`
	Inventory []InventoryItem `json:"inventory"`
	Friends   []FriendInfo    `json:"friends"`
}

// FriendInfo includes friend's name for UI
type FriendInfo struct {
	FriendID string `db:"friend_id" json:"friendId"`
	Username string `db:"username" json:"username"`
	Status   string `db:"status" json:"status"`
}

type GrantRewardResponse struct {
	Profile       PlayerProfile
	GrantedItems  []InventoryItem
	Progression   ProgressionState
	LeveledUp     bool
	PreviousLevel int
}
