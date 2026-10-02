package social

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"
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
			var envelope MatchFoundAnnouncement
			if err := json.Unmarshal([]byte(msgBody), &envelope); err != nil {
				slog.ErrorContext(ctx, "matchmaker event unmarshal failed", "err", err)
				return
			}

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

// playerMatchFoundEvent builds the match.found payload for one player:
// shared match info plus only that player's join ticket.
func playerMatchFoundEvent(envelope MatchFoundAnnouncement, userID string) MatchFoundEvent {
	event := envelope.Event // struct copy — the shared envelope is never mutated
	event.JoinTicket = envelope.JoinTickets[userID]
	return event
}
