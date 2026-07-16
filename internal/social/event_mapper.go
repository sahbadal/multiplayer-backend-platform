package social

import pb "github.com/sahbadal/multiplayer-backend-platform/pb/social"

// stringToProtoType converts wire string → proto enum (Client → Server)
var stringToProtoType = map[string]pb.MessageType{
	EventFriendRequest: pb.MessageType_FRIEND_REQUEST,
	EventFriendAccept:  pb.MessageType_FRIEND_ACCEPT,
	EventFriendDecline: pb.MessageType_FRIEND_DECLINE,

	EventPartyInvite:  pb.MessageType_PARTY_INVITE,
	EventPartyJoin:    pb.MessageType_PARTY_JOIN,
	EventPartyLeave:   pb.MessageType_PARTY_LEAVE,
	EventPartyDisband: pb.MessageType_PARTY_DISBAND,
	EventPartyDecline: pb.MessageType_PARTY_DECLINE,

	EventPartyChat:   pb.MessageType_PARTY_CHAT,
	EventDirectChat:  pb.MessageType_DIRECT_CHAT,
	EventMatchAccept: pb.MessageType_MATCH_ACCEPT,

	EventNotificationList:        pb.MessageType_NOTIFICATION_LIST,
	EventNotificationUnreadCount: pb.MessageType_NOTIFICATION_UNREAD_COUNT,
	EventNotificationMarkRead:    pb.MessageType_NOTIFICATION_MARK_READ,
	EventNotificationMarkAllRead: pb.MessageType_NOTIFICATION_MARK_ALL_READ,

	EventPing: pb.MessageType_PING,
}

// protoTypeToString converts proto enum → wire string (Server → Client)
var protoTypeToString = map[pb.MessageType]string{
	pb.MessageType_FRIEND_ONLINE:           EventFriendOnline,
	pb.MessageType_FRIEND_OFFLINE:          EventFriendOffline,
	pb.MessageType_FRIEND_REQUEST_RECEIVED: EventFriendRequestRecv,
	pb.MessageType_FRIEND_ACCEPTED:         EventFriendAccepted,

	pb.MessageType_PARTY_INVITE_RECEIVED: EventPartyInviteRecv,
	pb.MessageType_PARTY_JOINED:          EventPartyJoined,
	pb.MessageType_PARTY_MEMBER_LEFT:     EventPartyMemberLeft,
	pb.MessageType_PARTY_DISBANDED:       EventPartyDisbanded,
	pb.MessageType_PARTY_DECLINED:        EventPartyDeclined,
	pb.MessageType_PARTY_LEADER_CHANGED:  EventPartyLeaderChanged,

	pb.MessageType_PARTY_CHAT_RECEIVED:     EventPartyChatRecv,
	pb.MessageType_DIRECT_CHAT_RECEIVED:    EventDirectChatRecv,
	pb.MessageType_MATCH_READY_CHECK:       EventMatchReadyCheck,
	pb.MessageType_PARTY_STATE_UPDATED:     EventPartyStateUpd,
	pb.MessageType_SESSION_RESUMED:         EventSessionResumed,
	pb.MessageType_PRESENCE_STATUS_UPDATED: EventPresenceStatusUpdated,

	pb.MessageType_NOTIFICATION_CREATED:         EventNotificationCreated,
	pb.MessageType_NOTIFICATION_LIST_RESULT:     EventNotificationListResult,
	pb.MessageType_NOTIFICATION_UNREAD_RESULT:   EventNotificationUnreadResult,
	pb.MessageType_NOTIFICATION_MARKED_READ:     EventNotificationMarkedRead,
	pb.MessageType_NOTIFICATION_ALL_MARKED_READ: EventNotificationAllMarkedRead,

	pb.MessageType_PONG:  EventPong,
	pb.MessageType_ERROR: EventError,
}
