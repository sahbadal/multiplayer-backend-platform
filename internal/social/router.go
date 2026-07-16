package social

import (
	"context"
	"log/slog"
)

type Router struct {
	social       *SocialHandler
	party        *PartyHandler
	presence     *PresenceStore
	notification *NotificationHandler
}

func NewRouter(social *SocialHandler, party *PartyHandler, presence *PresenceStore, notification *NotificationHandler) *Router {
	return &Router{
		social:       social,
		party:        party,
		presence:     presence,
		notification: notification,
	}
}

// Handle routes an incoming message to the correct handler
func (r *Router) Handle(ctx context.Context, client *Client, msg IncomingMessage) {
	slog.InfoContext(ctx, "incoming message", "type", msg.Type, "userID", client.UserID)

	switch msg.Type {

	// Friend
	case EventFriendRequest:
		r.social.HandleFriendRequest(ctx, client, msg.Payload)

	case EventFriendAccept:
		r.social.HandleFriendAccept(ctx, client, msg.Payload)

	case EventFriendDecline:
		r.social.HandleFriendDecline(ctx, client, msg.Payload)

	// Party
	case EventPartyInvite:
		r.party.HandlePartyInvite(ctx, client, msg.Payload)

	case EventPartyJoin:
		r.party.HandlePartyJoin(ctx, client, msg.Payload)

	case EventPartyLeave:
		r.party.HandlePartyLeave(ctx, client, msg.Payload)

	case EventPartyDisband:
		r.party.HandlePartyDisband(ctx, client, msg.Payload)

	case EventPartyDecline:
		r.party.HandlePartyDecline(ctx, client, msg.Payload)

	case EventPartyChat:
		r.social.HandlePartyChat(ctx, client, msg.Payload)

	case EventDirectChat:
		r.social.HandleDirectChat(ctx, client, msg.Payload)
	// match
	case EventMatchQueueJoin:
		r.social.HandleMatchQueueJoin(ctx, client, msg.Payload)

	case EventMatchQueueLeave:
		r.social.HandleMatchQueueLeave(ctx, client, msg.Payload)

	case EventMatchAccept:
		r.social.HandleMatchAccept(ctx, client, msg.Payload)

	// Notifications
	case EventNotificationList:
		r.notification.HandleList(ctx, client, msg.Payload)

	case EventNotificationUnreadCount:
		r.notification.HandleUnreadCount(ctx, client)

	case EventNotificationMarkRead:
		r.notification.HandleMarkRead(ctx, client, msg.Payload)

	case EventNotificationMarkAllRead:
		r.notification.HandleMarkAllRead(ctx, client)

	// System
	case EventPing:

		// Refresh presence TTL on ping
		if err := r.presence.Refresh(ctx, client.UserID); err != nil {
			slog.WarnContext(ctx, "presence refresh failed", "userID", client.UserID, "err", err)
		}

		client.Send(NewOutgoing(EventPong, nil))

	default:
		slog.WarnContext(ctx, "unknown message type", "type", msg.Type, "userID", client.UserID)
		client.SendError("unknown message type: " + msg.Type)
	}
}
