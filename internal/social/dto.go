package social

// Friend DTOs
type FriendRequestPayload struct {
	ToUserID string `json:"toUserId"`
}

type FriendAcceptPayload struct {
	FromUserID string `json:"fromUserId"`
}

type FriendDeclinePayload struct {
	FromUserID string `json:"fromUserId"`
}

// Server → Client
type FriendOnlineEvent struct {
	UserID string `json:"userId"`
}

type FriendOfflineEvent struct {
	UserID string `json:"userId"`
}

type FriendRequestReceivedEvent struct {
	FromUserID string `json:"fromUserId"`
}

type FriendAcceptedEvent struct {
	ByUserID string `json:"byUserId"`
}

// Party DTOs
type PartyInvitePayload struct {
	ToUserID string `json:"toUserId"`
}

type PartyJoinPayload struct {
	PartyID string `json:"partyId"`
}

type PartyLeavePayload struct {
	PartyID string `json:"partyId"`
}

type PartyDisbandPayload struct {
	PartyID string `json:"partyId"`
}

// Party decline
type PartyDeclinePayload struct {
	PartyID string `json:"partyId"`
}

type PartyDeclinedEvent struct {
	PartyID  string `json:"partyId"`
	ByUserID string `json:"byUserId"`
}

// Leadership transfer event
type PartyLeaderChangedEvent struct {
	PartyID     string `json:"partyId"`
	NewLeaderID string `json:"newLeaderId"`
}

// Server → Client
type PartyInviteReceivedEvent struct {
	PartyID    string `json:"partyId"`
	FromUserID string `json:"fromUserId"`
}

type PartyJoinedEvent struct {
	PartyID string   `json:"partyId"`
	Members []string `json:"members"`
}

type PartyMemberLeftEvent struct {
	PartyID string `json:"partyId"`
	UserID  string `json:"userId"`
}

type PartyDisbandedEvent struct {
	PartyID string `json:"partyId"`
}

type PartyStateUpdatedEvent struct {
	PartyID       string `json:"partyId"`
	ActivityState string `json:"activityState"` // "idle" | "searching" | "playing"
}

// Chat DTOs
type PartyChatPayload struct {
	Message string `json:"message"`
}

type DirectChatPayload struct {
	TargetUserID string `json:"targetUserId"`
	Message      string `json:"message"`
}

// Server → Client Chat Events
type PartyChatReceivedEvent struct {
	SenderID  string `json:"senderId"`
	Message   string `json:"message"`
	Timestamp int64  `json:"ts"`
}

type DirectChatReceivedEvent struct {
	SenderID  string `json:"senderId"`
	Message   string `json:"message"`
	Timestamp int64  `json:"ts"`
}

// Match Ready Check DTOs
type MatchAcceptPayload struct {
	MatchToken string `json:"matchToken"`
}

// Server → Client Ready Check Event
type MatchReadyCheckEvent struct {
	MatchToken string `json:"matchToken"`
	TimeoutSec int    `json:"timeoutSec"`
}

type MatchFoundEvent struct {
	MatchID    string   `json:"matchId"`
	ServerAddr string   `json:"serverAddr"`
	JoinTicket string   `json:"joinTicket,omitempty"`
	Players    []string `json:"players"`
	Mode       string   `json:"mode"`
	Region     string   `json:"region"`
}

type MatchFoundAnnouncement struct {
	Type          string            `json:"type"`
	TargetUserIDs []string          `json:"targetUserIds"`
	JoinTickets   map[string]string `json:"joinTickets"`
	Event         MatchFoundEvent   `json:"event"`
}

// MatchEndedEvent is sent to players when their match is over.
type MatchEndedEvent struct {
	MatchID string `json:"matchId"`
	Mode    string `json:"mode"`
	Region  string `json:"region"`
}

type MatchEndedAnnouncement struct {
	Type          string          `json:"type"`
	TargetUserIDs []string        `json:"targetUserIds"`
	Event         MatchEndedEvent `json:"event"`
}

type MatchQueueJoinPayload struct {
	Mode   string `json:"mode"`
	Region string `json:"region"`
}

type MatchQueueLeavePayload struct {
	Mode   string `json:"mode"`
	Region string `json:"region"`
}

type MatchQueuedEvent struct {
	Mode          string `json:"mode"`
	Region        string `json:"region"`
	AlreadyQueued bool   `json:"alreadyQueued"`
	QueueSize     int64  `json:"queueSize"`
}

type SessionResumedEvent struct {
	UserID       string `json:"userId"`
	ConnectionID string `json:"connectionId"`
	Status       string `json:"status"`
	PartyID      string `json:"partyId,omitempty"`
}

type PresenceStatusUpdatedEvent struct {
	UserID string `json:"userId"`
	Status string `json:"status"`
}
