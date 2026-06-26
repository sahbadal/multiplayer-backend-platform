package social

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
)

type SocialHandler struct {
	hub      *Hub
	pubsub   *PubSubService
	presence *PresenceStore
	repo     WSRepository
	cache    cache.SessionStore
}

func NewSocialHandler(hub *Hub, pubsub *PubSubService, presence *PresenceStore, repo WSRepository, store cache.SessionStore) *SocialHandler {
	return &SocialHandler{
		hub:      hub,
		pubsub:   pubsub,
		presence: presence,
		repo:     repo,
		cache:    store,
	}
}

func (s *SocialHandler) HandleFriendRequest(ctx context.Context, sender *Client, raw json.RawMessage) {
	var payload FriendRequestPayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.ToUserID == "" {
		sender.SendError("invalid friend.request payload")
		return
	}
	if payload.ToUserID == sender.UserID {
		sender.SendError("cannot send friend request to yourself")
		return
	}
	if err := s.repo.InsertFriendRequest(ctx, sender.UserID, payload.ToUserID); err != nil {
		slog.ErrorContext(ctx, "insert friend request failed", "err", err)
		sender.SendError("failed to send friend request")
		return
	}

	event := NewOutgoing(EventFriendRequestRecv, FriendRequestReceivedEvent{
		FromUserID: sender.UserID,
	})

	if !s.hub.SendToUser(ctx, payload.ToUserID, event) {
		if err := s.pubsub.PublishToUser(ctx, payload.ToUserID, event); err != nil {
			slog.ErrorContext(ctx, "pubsub publish failed", "err", err)
		}
	}
}

func (s *SocialHandler) HandleFriendAccept(ctx context.Context, receiver *Client, raw json.RawMessage) {
	var payload FriendAcceptPayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.FromUserID == "" {
		receiver.SendError("invalid friend.accept payload")
		return
	}

	if err := s.repo.AcceptFriendRequest(ctx, payload.FromUserID, receiver.UserID); err != nil {
		slog.ErrorContext(ctx, "accept friend request failed", "err", err)
		receiver.SendError("failed to accept friend request")
		return
	}

	// Meta cache invalidate
	if err := s.cache.Delete(ctx,
		fmt.Sprintf("profile:%s", receiver.UserID),
		fmt.Sprintf("profile:%s", payload.FromUserID),
	); err != nil {
		slog.WarnContext(ctx, "meta cache invalidation failed", "err", err)
	}

	// Notify A
	eventForA := NewOutgoing(EventFriendAccepted, FriendAcceptedEvent{
		ByUserID: receiver.UserID,
	})
	if !s.hub.SendToUser(ctx, payload.FromUserID, eventForA) {
		if err := s.pubsub.PublishToUser(ctx, payload.FromUserID, eventForA); err != nil {
			slog.ErrorContext(ctx, "pubsub publish failed", "err", err)
		}
	}
}

func (s *SocialHandler) HandleFriendDecline(ctx context.Context, receiver *Client, raw json.RawMessage) {
	var payload FriendDeclinePayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.FromUserID == "" {
		receiver.SendError("invalid friend.decline payload")
		return
	}
	if err := s.repo.DeclineFriendRequest(ctx, payload.FromUserID, receiver.UserID); err != nil {
		slog.ErrorContext(ctx, "decline friend request failed", "err", err)
		receiver.SendError("failed to decline friend request")
		return
	}
}

func (s *SocialHandler) HandlePartyChat(ctx context.Context, client *Client, raw json.RawMessage) {
	var payload PartyChatPayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.Message == "" {
		client.SendError("invalid chat payload")
		return
	}

	// 1. Check user's current party from DB/Cache
	partyID, err := s.repo.GetUserCurrentParty(ctx, client.UserID)
	if err != nil || partyID == "" {
		client.SendError("you are not in a party")
		return
	}

	// 2. Get all members in this party
	members, err := s.repo.GetPartyMembers(ctx, partyID)
	if err != nil {
		client.SendError("failed to fetch party members")
		return
	}

	event := NewOutgoing(EventPartyChatRecv, PartyChatReceivedEvent{
		SenderID:  client.UserID,
		Message:   payload.Message,
		Timestamp: time.Now().UnixMilli(),
	})

	// 3. Broadcast to everyone in the party across all instances
	for _, uid := range members {
		if uid == client.UserID {
			continue
		}
		if !s.hub.SendToUser(ctx, uid, event) {
			if err := s.pubsub.PublishToUser(ctx, uid, event); err != nil {
				slog.ErrorContext(ctx, "failed to pubsub party message", "target", uid, "err", err)
			}
		}
	}
}

func (s *SocialHandler) HandleDirectChat(ctx context.Context, client *Client, raw json.RawMessage) {
	var payload DirectChatPayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.TargetUserID == "" || payload.Message == "" {
		client.SendError("invalid direct chat payload")
		return
	}

	event := NewOutgoing(EventDirectChatRecv, DirectChatReceivedEvent{
		SenderID:  client.UserID,
		Message:   payload.Message,
		Timestamp: time.Now().UnixMilli(),
	})

	// Send to target user (Local first, then pubsub cross-instance)
	if !s.hub.SendToUser(ctx, payload.TargetUserID, event) {
		if err := s.pubsub.PublishToUser(ctx, payload.TargetUserID, event); err != nil {
			slog.ErrorContext(ctx, "failed to pubsub direct message", "target", payload.TargetUserID, "err", err)
		}
	}
}

func (s *SocialHandler) HandleMatchAccept(ctx context.Context, client *Client, raw json.RawMessage) {
	var payload MatchAcceptPayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.MatchToken == "" {
		client.SendError("invalid match accept payload")
		return
	}

	// Dynamic Redis/Valkey tracking key for this match ticket
	readyKey := fmt.Sprintf("match:ready:%s", payload.MatchToken)

	// Mark this specific user as accepted in the match cluster hash
	if _, err := s.cache.Increment(ctx, fmt.Sprintf("%s:%s", readyKey, client.UserID)); err != nil {
		slog.ErrorContext(ctx, "failed to track match acceptance", "user", client.UserID, "err", err)
		client.SendError("failed to process match acceptance")
		return
	}

	slog.InfoContext(ctx, "player accepted the match", "userID", client.UserID, "token", payload.MatchToken)
}
