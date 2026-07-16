package notification

import (
	"encoding/json"
	"time"
)

type Type string

const (
	TypeFriendRequest     Type = "friend_request"
	TypeFriendAccepted    Type = "friend_accepted"
	TypePartyInvite       Type = "party_invite"
	TypePartyLeaderChange Type = "party_leader_changed"
	TypeMatchFound        Type = "match_found"
	TypeRewardGranted     Type = "reward_granted"
	TypeLevelUp           Type = "level_up"
	TypeSystem            Type = "system"
)

type Notification struct {
	ID        string          `db:"id" json:"id"`
	UserID    string          `db:"user_id" json:"userId"`
	Type      Type            `db:"type" json:"type"`
	Title     string          `db:"title" json:"title"`
	Message   string          `db:"message" json:"message"`
	Data      json.RawMessage `db:"data" json:"data"`
	SourceID  *string         `db:"source_id" json:"sourceId,omitempty"`
	IsRead    bool            `db:"is_read" json:"isRead"`
	CreatedAt time.Time       `db:"created_at" json:"createdAt"`
	ReadAt    *time.Time      `db:"read_at" json:"readAt,omitempty"`
}

type CreateRequest struct {
	UserID   string
	Type     Type
	Title    string
	Message  string
	Data     string
	SourceID string
}

type ListRequest struct {
	UserID     string
	UnreadOnly bool
	Limit      int
	Offset     int
}
