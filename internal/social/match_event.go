package social

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"
)

type MatchEventSubscriber struct {
	store WSStore
	hub   *Hub
}

func NewMatchEventSubscriber(store WSStore, hub *Hub) *MatchEventSubscriber {
	return &MatchEventSubscriber{
		store: store,
		hub:   hub,
	}
}

func (s *MatchEventSubscriber) Subscribe(ctx context.Context) {
	slog.InfoContext(ctx, "matchmaker event subscriber starting")

	for {
		if ctx.Err() != nil {
			slog.InfoContext(ctx, "matchmaker event subscriber stopped")
			return
		}

		err := s.store.Subscribe(ctx, KeyMatchmakerEventsChannel(), func(msgBody string) {
			var envelope MatchFoundAnnouncement
			if err := json.Unmarshal([]byte(msgBody), &envelope); err != nil {
				slog.ErrorContext(ctx, "matchmaker event unmarshal failed", "err", err)
				return
			}

			event := NewOutgoing(EventMatchFound, envelope.Event)

			for _, userID := range envelope.TargetUserIDs {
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

		if err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "matchmaker event subscribe error, retrying in 2s", "err", err)
			time.Sleep(2 * time.Second)
			continue
		}

		slog.InfoContext(ctx, "matchmaker event subscriber stopped")
		return
	}
}
