package social

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/coder/websocket"
	config "github.com/sahbadal/multiplayer-backend-platform/config"
)

// Client represents a single connected player
type Client struct {
	UserID      string
	AccessToken string
	conn        *websocket.Conn
	send        chan []byte
	hub         *Hub
	done        chan struct{}
	closeOnce   sync.Once
	cfg         config.Config
}

// Hub is the central connection registry
type Hub struct {
	mu       sync.RWMutex
	clients  map[string]*Client // userID → Client
	jsonMode bool
}

// IncomingMessage is what client sends to server
type IncomingMessage struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// OutgoingMessage is what server sends to client
type OutgoingMessage struct {
	Type      string `json:"type"`
	Payload   any    `json:"payload"`
	Timestamp int64  `json:"ts"`
}

// Event types — client → server
const (
	EventFriendRequest = "friend.request"
	EventFriendAccept  = "friend.accept"
	EventFriendDecline = "friend.decline"

	EventPartyInvite  = "party.invite"
	EventPartyJoin    = "party.join"
	EventPartyLeave   = "party.leave"
	EventPartyDisband = "party.disband"
	EventPartyDecline = "party.decline"

	EventPartyChat       = "chat.party"
	EventDirectChat      = "chat.direct"
	EventMatchAccept     = "match.accept"
	EventMatchQueueJoin  = "match.queue_join"
	EventMatchQueueLeave = "match.queue_leave"

	EventNotificationList        = "notification.list"
	EventNotificationUnreadCount = "notification.unread_count"
	EventNotificationMarkRead    = "notification.mark_read"
	EventNotificationMarkAllRead = "notification.mark_all_read"

	EventPing = "ping"
)

// Event types — server → client
const (
	EventFriendOnline      = "friend.online"
	EventFriendOffline     = "friend.offline"
	EventFriendRequestRecv = "friend.request.received"
	EventFriendAccepted    = "friend.accepted"

	EventPartyInviteRecv    = "party.invite.received"
	EventPartyJoined        = "party.joined"
	EventPartyMemberLeft    = "party.member.left"
	EventPartyDisbanded     = "party.disbanded"
	EventPartyDeclined      = "party.declined"
	EventPartyLeaderChanged = "party.leader.changed"

	EventPartyChatRecv         = "chat.party.received"
	EventDirectChatRecv        = "chat.direct.received"
	EventMatchReadyCheck       = "match.ready_check"
	EventMatchFound            = "match.found"
	EventMatchEnded            = "match.ended"
	EventMatchQueued           = "match.queued"
	EventPartyStateUpd         = "party.state.updated"
	EventSessionResumed        = "session.resumed"
	EventPresenceStatusUpdated = "presence.status.updated"

	EventNotificationCreated       = "notification.created"
	EventNotificationListResult    = "notification.list.result"
	EventNotificationUnreadResult  = "notification.unread_count.result"
	EventNotificationMarkedRead    = "notification.marked_read"
	EventNotificationAllMarkedRead = "notification.all_marked_read"

	EventPong  = "pong"
	EventError = "error"
)

// NewOutgoing builds a server → client message with current timestamp
func NewOutgoing(eventType string, payload any) OutgoingMessage {
	return OutgoingMessage{
		Type:      eventType,
		Payload:   payload,
		Timestamp: time.Now().UnixMilli(),
	}
}
