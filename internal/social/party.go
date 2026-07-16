package social

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/sahbadal/multiplayer-backend-platform/internal/notification"
)

type PartyHandler struct {
	hub           *Hub
	pubsub        *PubSubService
	repo          WSRepository
	notifications notification.Service
}

func NewPartyHandler(hub *Hub, pubsub *PubSubService, repo WSRepository, notifications notification.Service) *PartyHandler {
	return &PartyHandler{hub: hub, pubsub: pubsub, repo: repo, notifications: notifications}
}

func (p *PartyHandler) HandlePartyInvite(ctx context.Context, sender *Client, raw json.RawMessage) {
	// Parse the incoming payload and validate required fields
	var payload PartyInvitePayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.ToUserID == "" {
		sender.SendError("invalid party.invite payload")
		return
	}

	// Prevent users from inviting themselves
	if payload.ToUserID == sender.UserID {
		sender.SendError("cannot invite yourself")
		return
	}

	// Check whether the sender already belongs to a party
	partyID, err := p.repo.GetUserCurrentParty(ctx, sender.UserID)
	if err != nil {
		slog.ErrorContext(ctx, "get current party failed", "err", err)
		sender.SendError("failed to check party status")
		return
	}

	// If the sender has no party, create one and add them as the leader
	if partyID == "" {

		partyID, err = p.repo.CreateParty(ctx, sender.UserID, 4)
		if err != nil {
			slog.ErrorContext(ctx, "create party failed", "err", err)
			sender.SendError("failed to create party")
			return
		}
		if err := p.repo.AddPartyMember(ctx, partyID, sender.UserID); err != nil {
			slog.ErrorContext(ctx, "add leader to party failed", "err", err)
			sender.SendError("failed to setup party")
			return
		}

		p.updateAndBroadcastPartyState(ctx, partyID, PartyStateIdle)
	}

	// Invite row persist karo taaki join pe verify kar sakein
	if err := p.repo.InsertPartyInvite(ctx, partyID, sender.UserID, payload.ToUserID); err != nil {
		slog.ErrorContext(ctx, "insert party invite failed", "err", err)
		sender.SendError("failed to create invite")
		return
	}

	notificationData, err := json.Marshal(map[string]string{
		"partyId":   partyID,
		"invitedBy": sender.UserID,
	})
	if err != nil {
		slog.WarnContext(ctx, "marshal party invite notification data failed",
			"partyID", partyID,
			"invitedUserID", payload.ToUserID,
			"err", err,
		)
	} else if p.notifications != nil {
		_, _, err := p.notifications.Create(ctx, notification.CreateRequest{
			UserID:   payload.ToUserID,
			Type:     notification.TypePartyInvite,
			Title:    "Party Invite",
			Message:  "You received a party invite",
			Data:     string(notificationData),
			SourceID: partyID,
		})
		if err != nil {
			// Notification failure se actual party invite fail nahi karenge.
			slog.WarnContext(ctx, "create party invite notification failed",
				"partyID", partyID,
				"invitedUserID", payload.ToUserID,
				"err", err,
			)
		}
	}

	// Build the outgoing party invite event
	event := NewOutgoing(EventPartyInviteRecv, PartyInviteReceivedEvent{
		PartyID:    partyID,
		FromUserID: sender.UserID,
	})

	// Try sending directly to the target user, fallback to pubsub if offline
	if !p.hub.SendToUser(ctx, payload.ToUserID, event) {
		if err := p.pubsub.PublishToUser(ctx, payload.ToUserID, event); err != nil {
			slog.ErrorContext(ctx, "pubsub publish failed", "err", err)
		}
	}
}

func (p *PartyHandler) HandlePartyJoin(ctx context.Context, client *Client, raw json.RawMessage) {
	// Parse incoming payload and validate required fields
	var payload PartyJoinPayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.PartyID == "" {
		client.SendError("invalid party.join payload")
		return
	}

	// Verify pending invite exists before allowing join
	hasInvite, err := p.repo.HasPendingInvite(ctx, payload.PartyID, client.UserID)
	if err != nil {
		slog.ErrorContext(ctx, "invite check failed", "err", err)
		client.SendError("failed to verify invite")
		return
	}
	if !hasInvite {
		client.SendError("no pending invite for this party")
		return
	}

	// Add the client to the requested party
	if err := p.repo.AddPartyMember(ctx, payload.PartyID, client.UserID); err != nil {
		slog.ErrorContext(ctx, "add party member failed", "err", err)
		client.SendError("failed to join party")
		return
	}

	// Mark invite as used so it cannot be replayed
	if err := p.repo.ConsumePartyInvite(ctx, payload.PartyID, client.UserID); err != nil {
		slog.WarnContext(ctx, "consume invite failed", "err", err)
	}

	// Retrieve the updated member list for the party
	members, err := p.repo.GetPartyMembers(ctx, payload.PartyID)
	if err != nil {
		slog.ErrorContext(ctx, "get party members failed", "err", err)
		return
	}

	// Notify all party members that the party has been joined
	event := NewOutgoing(EventPartyJoined, PartyJoinedEvent{
		PartyID: payload.PartyID,
		Members: members,
	})
	p.broadcastToParty(ctx, members, event)
}

func (p *PartyHandler) HandlePartyDecline(ctx context.Context, client *Client, raw json.RawMessage) {
	// Parse incoming payload and validate required fields
	var payload PartyDeclinePayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.PartyID == "" {
		client.SendError("invalid party.decline payload")
		return
	}

	// Find the party leader to send the decline notification
	leaderID, err := p.repo.GetPartyLeader(ctx, payload.PartyID)
	if err != nil {
		slog.ErrorContext(ctx, "get party leader failed", "err", err)
		return
	}

	// Send the decline event to the party leader
	event := NewOutgoing(EventPartyDeclined, PartyDeclinedEvent{
		PartyID:  payload.PartyID,
		ByUserID: client.UserID,
	})
	if !p.hub.SendToUser(ctx, leaderID, event) {
		if err := p.pubsub.PublishToUser(ctx, leaderID, event); err != nil {
			slog.ErrorContext(ctx, "pubsub publish failed", "err", err)
		}
	}
}

func (p *PartyHandler) HandlePartyLeave(ctx context.Context, client *Client, raw json.RawMessage) {
	// Parse and validate the incoming leave payload
	var payload PartyLeavePayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.PartyID == "" {
		client.SendError("invalid party.leave payload")
		return
	}

	// Get the current party leader before removing the member
	leaderID, err := p.repo.GetPartyLeader(ctx, payload.PartyID)
	if err != nil {
		slog.ErrorContext(ctx, "get party leader failed", "err", err)
		return
	}

	// Remove the client from the party
	if err := p.repo.RemovePartyMember(ctx, payload.PartyID, client.UserID); err != nil {
		slog.ErrorContext(ctx, "remove party member failed", "err", err)
		return
	}

	// Retrieve remaining members to notify them of the leave
	members, err := p.repo.GetPartyMembers(ctx, payload.PartyID)
	if err != nil {
		slog.ErrorContext(ctx, "get party members failed", "err", err)
		return
	}

	// Broadcast the member-left event to remaining party members
	leaveEvent := NewOutgoing(EventPartyMemberLeft, PartyMemberLeftEvent{
		PartyID: payload.PartyID,
		UserID:  client.UserID,
	})
	p.broadcastToParty(ctx, members, leaveEvent)

	// If the leaving member was the leader, handle leadership transfer or disband
	if client.UserID == leaderID {
		// No members left, disband the party
		if len(members) == 0 {
			if err := p.repo.DisbandParty(ctx, payload.PartyID); err != nil {
				slog.ErrorContext(ctx, "auto disband failed", "err", err)
			}
			return
		}

		// Transfer leadership to the next remaining member
		newLeaderID := members[0]
		if err := p.repo.UpdatePartyLeader(ctx, payload.PartyID, newLeaderID); err != nil {
			slog.ErrorContext(ctx, "leadership transfer failed", "err", err)
			return
		}

		leaderEvent := NewOutgoing(EventPartyLeaderChanged, PartyLeaderChangedEvent{
			PartyID:     payload.PartyID,
			NewLeaderID: newLeaderID,
		})
		p.broadcastToParty(ctx, members, leaderEvent)
		slog.InfoContext(ctx, "leadership transferred", "partyID", payload.PartyID, "newLeader", newLeaderID)
	}
	if len(members) > 0 {
		p.updateAndBroadcastPartyState(ctx, payload.PartyID, PartyStateIdle)
	}
}

func (p *PartyHandler) HandlePartyDisband(ctx context.Context, client *Client, raw json.RawMessage) {
	// Parse incoming payload and validate required fields
	var payload PartyDisbandPayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.PartyID == "" {
		client.SendError("invalid party.disband payload")
		return
	}

	// Ensure only the current party leader can disband the party
	leaderID, err := p.repo.GetPartyLeader(ctx, payload.PartyID)
	if err != nil {
		slog.ErrorContext(ctx, "get party leader failed", "err", err)
		return
	}

	if client.UserID != leaderID {
		client.SendError("only leader can disband party")
		return
	}

	// Retrieve members before disbanding so they can be notified afterward
	members, _ := p.repo.GetPartyMembers(ctx, payload.PartyID)

	// Disband the party in the repository
	if err := p.repo.DisbandParty(ctx, payload.PartyID); err != nil {
		slog.ErrorContext(ctx, "disband party failed", "err", err)
		client.SendError("failed to disband party")
		return
	}

	// Notify former members that the party has been disbanded
	event := NewOutgoing(EventPartyDisbanded, PartyDisbandedEvent{PartyID: payload.PartyID})
	p.broadcastToParty(ctx, members, event)
}

func (p *PartyHandler) updateAndBroadcastPartyState(ctx context.Context, partyID string, state string) {
	if !IsValidPartyState(state) {
		slog.WarnContext(ctx, "invalid party state ignored",
			"partyID", partyID,
			"state", state,
		)
		return
	}

	if err := p.repo.UpdatePartyState(ctx, partyID, state); err != nil {
		slog.ErrorContext(ctx, "update party state failed",
			"partyID", partyID,
			"state", state,
			"err", err,
		)
		return
	}

	members, err := p.repo.GetPartyMembers(ctx, partyID)
	if err != nil {
		slog.ErrorContext(ctx, "get party members for state broadcast failed",
			"partyID", partyID,
			"err", err,
		)
		return
	}

	event := NewOutgoing(EventPartyStateUpd, PartyStateUpdatedEvent{
		PartyID:       partyID,
		ActivityState: state,
	})

	p.broadcastToParty(ctx, members, event)
}

func (p *PartyHandler) broadcastToParty(ctx context.Context, memberIDs []string, event OutgoingMessage) {
	// Send the same event to every member in the party
	for _, uid := range memberIDs {
		if !p.hub.SendToUser(ctx, uid, event) {
			// Fallback to pubsub if the user is not currently connected
			if err := p.pubsub.PublishToUser(ctx, uid, event); err != nil {
				slog.ErrorContext(ctx, "pubsub broadcast failed", "err", err, "userID", uid)
			}
		}
	}
}
