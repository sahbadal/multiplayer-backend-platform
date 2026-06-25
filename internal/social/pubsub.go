package social

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"
)

type PubSubMessage struct {
	TargetUserID string          `json:"targetUserId"`
	Event        OutgoingMessage `json:"event"`
}

type PubSubService struct {
	store WSStore
	hub   *Hub
}

func NewPubSubService(store WSStore, hub *Hub) *PubSubService {
	return &PubSubService{store: store, hub: hub}
}

func (p *PubSubService) PublishToUser(ctx context.Context, targetUserID string, event OutgoingMessage) error {
	envelope := PubSubMessage{
		TargetUserID: targetUserID,
		Event:        event,
	}
	data, err := json.Marshal(envelope)
	if err != nil {
		return err
	}
	return p.store.Publish(ctx, KeyPubSubChannel(), string(data))
}

func (p *PubSubService) Subscribe(ctx context.Context) {
	slog.InfoContext(ctx, "pubsub subscriber starting")

	for {
		// Context cancel = stop
		if ctx.Err() != nil {
			slog.InfoContext(ctx, "pubsub subscriber stopped")
			return
		}

		err := p.store.Subscribe(ctx, KeyPubSubChannel(), func(msgBody string) {
			var envelope PubSubMessage
			if err := json.Unmarshal([]byte(msgBody), &envelope); err != nil {
				slog.ErrorContext(ctx, "pubsub unmarshal failed", "err", err)
				return
			}
			p.hub.SendToUser(ctx, envelope.TargetUserID, envelope.Event)
		})

		if err != nil && ctx.Err() == nil {
			// Valkey connection drop - retry in 2s
			slog.ErrorContext(ctx, "pubsub subscribe error, retrying in 2s", "err", err)
			time.Sleep(2 * time.Second)
			continue
		}

		// Context cancelled — clean exit
		slog.InfoContext(ctx, "pubsub subscriber stopped")
		return
	}
}
