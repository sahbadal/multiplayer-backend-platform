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
	hub        *Hub
	pubsub     *PubSubService
	presence   *PresenceStore
	repo       WSRepository
	cache      cache.SessionStore
	matchmaker *MatchmakerClient
	profile    *ProfileClient
}

func NewSocialHandler(hub *Hub, pubsub *PubSubService, presence *PresenceStore, repo WSRepository, store cache.SessionStore, matchmaker *MatchmakerClient, profile *ProfileClient) *SocialHandler {
	return &SocialHandler{
		hub:        hub,
		pubsub:     pubsub,
		presence:   presence,
		repo:       repo,
		cache:      store,
		matchmaker: matchmaker,
		profile:    profile,
	}
}

func (s *SocialHandler) publishPresenceStatus(ctx context.Context, userID string, status string) {
	event := NewOutgoing(EventPresenceStatusUpdated, PresenceStatusUpdatedEvent{
		UserID: userID,
		Status: status,
	})

	if !s.hub.SendToUser(ctx, userID, event) {
		if err := s.pubsub.PublishToUser(ctx, userID, event); err != nil {
			slog.WarnContext(ctx, "publish self presence status failed",
				"userID", userID,
				"status", status,
				"err", err,
			)
		}
	}

	friendIDs, err := s.repo.GetFriendIDs(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "get friends for presence status failed",
			"userID", userID,
			"err", err,
		)
		return
	}

	NotifyFriendsOnline(ctx, s.hub, s.pubsub, friendIDs, event)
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

	// Only friends can send direct messages to each other
	friends, err := s.repo.AreFriends(ctx, client.UserID, payload.TargetUserID)
	if err != nil {
		slog.ErrorContext(ctx, "friends check failed", "err", err)
		client.SendError("failed to verify friendship")
		return
	}
	if !friends {
		client.SendError("can only send direct messages to friends")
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

func (s *SocialHandler) HandleMatchQueueJoin(ctx context.Context, client *Client, raw json.RawMessage) {
	var payload MatchQueueJoinPayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.Mode == "" {
		client.SendError("invalid match.queue_join payload")
		return
	}

	if payload.Region == "" {
		payload.Region = "local"
	}

	stats, err := s.profile.GetMatchmakingStats(ctx, client.AccessToken)
	if err != nil {
		client.SendError("failed to load matchmaking stats")
		return
	}

	skillRating := stats.CasualMmr
	if payload.Mode == "ranked" {
		skillRating = stats.RankedMmr
	}

	alreadyQueued, queueSize, err := s.matchmaker.JoinQueue(ctx, client.UserID, payload.Mode, payload.Region, skillRating)
	if err != nil {
		slog.ErrorContext(ctx, "match queue join failed", "userID", client.UserID, "err", err)
		client.SendError("failed to join matchmaking queue")
		return
	}

	if err := s.presence.UpdateStatus(ctx, client.UserID, PresenceStatusQueueing); err != nil {
		slog.WarnContext(ctx, "presence status update failed",
			"userID", client.UserID,
			"status", PresenceStatusQueueing,
			"err", err,
		)
	} else {
		s.publishPresenceStatus(ctx, client.UserID, PresenceStatusQueueing)
	}

	client.Send(NewOutgoing(EventMatchQueued, MatchQueuedEvent{
		Mode:          payload.Mode,
		Region:        payload.Region,
		AlreadyQueued: alreadyQueued,
		QueueSize:     queueSize,
	}))
}

func (s *SocialHandler) HandleMatchQueueLeave(ctx context.Context, client *Client, raw json.RawMessage) {
	var payload MatchQueueLeavePayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.Mode == "" {
		client.SendError("invalid match.queue_leave payload")
		return
	}

	if payload.Region == "" {
		payload.Region = "local"
	}

	if err := s.matchmaker.LeaveQueue(ctx, client.UserID, payload.Mode, payload.Region); err != nil {
		slog.ErrorContext(ctx, "match queue leave failed", "userID", client.UserID, "err", err)
		client.SendError("failed to leave matchmaking queue")
		return
	}

	if err := s.presence.UpdateStatus(ctx, client.UserID, PresenceStatusOnline); err != nil {
		slog.WarnContext(ctx, "presence status update failed",
			"userID", client.UserID,
			"status", PresenceStatusOnline,
			"err", err,
		)
	} else {
		s.publishPresenceStatus(ctx, client.UserID, PresenceStatusOnline)
	}

	client.Send(NewOutgoing("match.queue_left", map[string]string{
		"mode":   payload.Mode,
		"region": payload.Region,
	}))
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
