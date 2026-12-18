package social

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"
)

// Announcement types the matchmaker publishes on the events channel.
const (
	matchAnnouncementFound = "match.found"
	matchAnnouncementEnded = "match.ended"
)

type MatchEventSubscriber struct {
	store    WSStore
	hub      *Hub
	pubsub   *PubSubService
	repo     WSRepository
	presence *PresenceStore
}

func NewMatchEventSubscriber(store WSStore, hub *Hub, pubsub *PubSubService, repo WSRepository, presence *PresenceStore) *MatchEventSubscriber {
	return &MatchEventSubscriber{
		store:    store,
		hub:      hub,
		pubsub:   pubsub,
		repo:     repo,
		presence: presence,
	}
}

func (s *MatchEventSubscriber) Subscribe(ctx context.Context) {
	slog.InfoContext(ctx, "matchmaker event subscriber starting")

	for {
		// stop if server is shutting down
		if ctx.Err() != nil {
			slog.InfoContext(ctx, "matchmaker event subscriber stopped")
			return
		}

		// listen on matchmaker:events channel
		err := s.store.Subscribe(ctx, KeyMatchmakerEventsChannel(), func(msgBody string) {
			s.handleAnnouncement(ctx, msgBody)
		})

		// retry on subscribe error
		if err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "matchmaker event subscribe error, retrying in 2s", "err", err)
			time.Sleep(2 * time.Second)
			continue
		}

		slog.InfoContext(ctx, "matchmaker event subscriber stopped")
		return
	}
}

// announcementType reads only the "type" field of a matchmaker message.
// Messages without a type are treated as match.found.
func announcementType(msgBody string) (string, error) {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal([]byte(msgBody), &head); err != nil {
		return "", err
	}
	if head.Type == "" {
		return matchAnnouncementFound, nil
	}
	return head.Type, nil
}

func (s *MatchEventSubscriber) handleAnnouncement(ctx context.Context, msgBody string) {
	kind, err := announcementType(msgBody)
	if err != nil {
		slog.ErrorContext(ctx, "matchmaker event unmarshal failed", "err", err)
		return
	}

	switch kind {
	case matchAnnouncementFound:
		var envelope MatchFoundAnnouncement
		if err := json.Unmarshal([]byte(msgBody), &envelope); err != nil {
			slog.ErrorContext(ctx, "match found unmarshal failed", "err", err)
			return
		}
		s.handleMatchFound(ctx, envelope)

	case matchAnnouncementEnded:
		var envelope MatchEndedAnnouncement
		if err := json.Unmarshal([]byte(msgBody), &envelope); err != nil {
			slog.ErrorContext(ctx, "match ended unmarshal failed", "err", err)
			return
		}
		s.handleMatchEnded(ctx, envelope)

	default:
		slog.WarnContext(ctx, "unknown matchmaker event type ignored", "type", kind)
	}
}

func (s *MatchEventSubscriber) handleMatchFound(ctx context.Context, envelope MatchFoundAnnouncement) {
	// collect unique party IDs from all matched players
	partyIDs := make(map[string]struct{})
	soloUserIDs := make([]string, 0)
	for _, userID := range envelope.TargetUserIDs {
		partyID, err := s.repo.GetUserCurrentParty(ctx, userID)
		if err != nil {
			slog.WarnContext(ctx, "get user party for match found failed",
				"userID", userID,
				"matchID", envelope.Event.MatchID,
				"err", err,
			)
			continue
		}

		if partyID != "" {
			partyIDs[partyID] = struct{}{}
		} else {
			soloUserIDs = append(soloUserIDs, userID)
		}
	}

	// update each party to "playing" state and notify members
	for partyID := range partyIDs {
		if err := s.repo.UpdatePartyState(ctx, partyID, PartyStatePlaying); err != nil {
			slog.WarnContext(ctx, "update party state to playing failed",
				"partyID", partyID,
				"matchID", envelope.Event.MatchID,
				"err", err,
			)
			continue
		}

		// fetch party members to notify
		members, err := s.repo.GetPartyMembers(ctx, partyID)
		if err != nil {
			slog.WarnContext(ctx, "get party members for playing state broadcast failed",
				"partyID", partyID,
				"matchID", envelope.Event.MatchID,
				"err", err,
			)
			continue
		}

		stateEvent := NewOutgoing(EventPartyStateUpd, PartyStateUpdatedEvent{
			PartyID:       partyID,
			ActivityState: PartyStatePlaying,
		})

		for _, memberID := range members {
			// update member presence to playing
			if err := s.presence.UpdateStatus(ctx, memberID, PresenceStatusPlaying); err != nil {
				slog.WarnContext(ctx, "presence status update to playing failed",
					"userID", memberID,
					"partyID", partyID,
					"matchID", envelope.Event.MatchID,
					"err", err,
				)
			}

			// send party state update (hub first, pubsub fallback)
			if !s.hub.SendToUser(ctx, memberID, stateEvent) {
				if err := s.pubsub.PublishToUser(ctx, memberID, stateEvent); err != nil {
					slog.WarnContext(ctx, "publish playing state failed",
						"userID", memberID,
						"partyID", partyID,
						"err", err,
					)
				}
			}

			// send presence status update to member
			presenceEvent := NewOutgoing(EventPresenceStatusUpdated, PresenceStatusUpdatedEvent{
				UserID: memberID,
				Status: PresenceStatusPlaying,
			})

			if !s.hub.SendToUser(ctx, memberID, presenceEvent) {
				if err := s.pubsub.PublishToUser(ctx, memberID, presenceEvent); err != nil {
					slog.WarnContext(ctx, "publish playing presence failed",
						"userID", memberID,
						"partyID", partyID,
						"err", err,
					)
				}
			}
		}
	}

	// update solo players to "playing" state and notify them
	for _, userID := range soloUserIDs {
		if err := s.presence.UpdateStatus(ctx, userID, PresenceStatusPlaying); err != nil {
			slog.WarnContext(ctx, "solo presence status update to playing failed",
				"userID", userID,
				"matchID", envelope.Event.MatchID,
				"err", err,
			)
			continue
		}

		presenceEvent := NewOutgoing(EventPresenceStatusUpdated, PresenceStatusUpdatedEvent{
			UserID: userID,
			Status: PresenceStatusPlaying,
		})

		if !s.hub.SendToUser(ctx, userID, presenceEvent) {
			if err := s.pubsub.PublishToUser(ctx, userID, presenceEvent); err != nil {
				slog.WarnContext(ctx, "publish solo playing presence failed",
					"userID", userID,
					"matchID", envelope.Event.MatchID,
					"err", err,
				)
			}
		}
	}

	// deliver match.found to every matched player — each one gets
	// only their own join ticket, never another player's.
	for _, userID := range envelope.TargetUserIDs {
		event := NewOutgoing(EventMatchFound, playerMatchFoundEvent(envelope, userID))
		sent := s.hub.SendToUser(ctx, userID, event)
		if !sent {
			slog.WarnContext(ctx, "matched player not connected on this social instance",
				"userID", userID,
				"matchID", envelope.Event.MatchID,
				"mode", envelope.Event.Mode,
				"region", envelope.Event.Region,
			)
		}
	}

	slog.InfoContext(ctx, "match found event delivered",
		"matchID", envelope.Event.MatchID,
		"targets", len(envelope.TargetUserIDs),
		"mode", envelope.Event.Mode,
		"region", envelope.Event.Region,
	)
}

// handleMatchEnded moves players and their parties out of the "playing"
// state. Every social instance receives the announcement: state updates are
// idempotent, and each instance only sends events to its own connections.
func (s *MatchEventSubscriber) handleMatchEnded(ctx context.Context, envelope MatchEndedAnnouncement) {
	matchID := envelope.Event.MatchID

	// 1. parties back to idle
	partyIDs := make(map[string]struct{})
	for _, userID := range envelope.TargetUserIDs {
		partyID, err := s.repo.GetUserCurrentParty(ctx, userID)
		if err != nil {
			slog.WarnContext(ctx, "get user party for match ended failed",
				"userID", userID, "matchID", matchID, "err", err)
			continue
		}
		if partyID != "" {
			partyIDs[partyID] = struct{}{}
		}
	}

	for partyID := range partyIDs {
		if err := s.repo.UpdatePartyState(ctx, partyID, PartyStateIdle); err != nil {
			slog.WarnContext(ctx, "update party state to idle failed",
				"partyID", partyID, "matchID", matchID, "err", err)
			continue
		}

		members, err := s.repo.GetPartyMembers(ctx, partyID)
		if err != nil {
			slog.WarnContext(ctx, "get party members for idle state broadcast failed",
				"partyID", partyID, "matchID", matchID, "err", err)
			continue
		}

		stateEvent := NewOutgoing(EventPartyStateUpd, PartyStateUpdatedEvent{
			PartyID:       partyID,
			ActivityState: PartyStateIdle,
		})
		for _, memberID := range members {
			s.hub.SendToUser(ctx, memberID, stateEvent)
		}
	}

	// 2. presence playing -> online, 3. match.ended to each player
	ended := NewOutgoing(EventMatchEnded, envelope.Event)
	for _, userID := range envelope.TargetUserIDs {
		s.restoreOnlinePresence(ctx, userID, matchID)
		s.hub.SendToUser(ctx, userID, ended)
	}

	slog.InfoContext(ctx, "match ended event handled",
		"matchID", matchID,
		"targets", len(envelope.TargetUserIDs),
		"parties", len(partyIDs),
	)
}

// restoreOnlinePresence sets a player back to "online" after a match.
// Offline players are left alone, and so is a status the player changed
// themselves (e.g. "away").
func (s *MatchEventSubscriber) restoreOnlinePresence(ctx context.Context, userID, matchID string) {
	session, ok, err := s.presence.GetSession(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "get presence for match ended failed",
			"userID", userID, "matchID", matchID, "err", err)
		return
	}
	if !ok {
		return
	}

	if session.Status == PresenceStatusPlaying {
		if err := s.presence.UpdateStatus(ctx, userID, PresenceStatusOnline); err != nil {
			slog.WarnContext(ctx, "presence status update to online failed",
				"userID", userID, "matchID", matchID, "err", err)
			return
		}
		session.Status = PresenceStatusOnline
	}

	// another social instance may have flipped the status first;
	// the player still needs the event on whichever instance holds them
	if session.Status == PresenceStatusOnline {
		s.hub.SendToUser(ctx, userID, NewOutgoing(EventPresenceStatusUpdated, PresenceStatusUpdatedEvent{
			UserID: userID,
			Status: PresenceStatusOnline,
		}))
	}
}

// playerMatchFoundEvent builds the match.found payload for one player:
// shared match info plus only that player's join ticket.
func playerMatchFoundEvent(envelope MatchFoundAnnouncement, userID string) MatchFoundEvent {
	event := envelope.Event // struct copy — the shared envelope is never mutated
	event.JoinTicket = envelope.JoinTickets[userID]
	return event
}
