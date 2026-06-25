package social

import (
	"context"
	"log/slog"
	"strings"
	"time"
)

type PresenceStore struct {
	store WSStore
	ttl   time.Duration
}

func NewPresenceStore(store WSStore, ttl time.Duration) *PresenceStore {
	return &PresenceStore{store: store, ttl: ttl}
}

func (p *PresenceStore) SetOnline(ctx context.Context, userID string) error {
	return p.store.Set(ctx, KeyPresence(userID), "1", p.ttl)
}

func (p *PresenceStore) SetOffline(ctx context.Context, userID string) error {
	return p.store.Delete(ctx, KeyPresence(userID))
}

func (p *PresenceStore) Refresh(ctx context.Context, userID string) error {
	return p.store.Expire(ctx, KeyPresence(userID), p.ttl)
}

func (p *PresenceStore) IsOnline(ctx context.Context, userID string) (bool, error) {

	val, err := p.store.Get(ctx, KeyPresence(userID))
	if err != nil {
		// Key not found = offline
		if isNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return val != "", nil
}

// Valkey "key not found" error check
func isNotFound(err error) bool {
	return err != nil && strings.Contains(err.Error(), "nil")
}

func (p *PresenceStore) GetOnlineFriends(ctx context.Context, friendIDs []string) ([]string, error) {
	if len(friendIDs) == 0 {
		return nil, nil
	}

	keys := make([]string, len(friendIDs))
	for i, id := range friendIDs {
		keys[i] = KeyPresence(id)
	}

	results, err := p.store.MGet(ctx, keys...)
	if err != nil {
		return nil, err
	}

	online := make([]string, 0)
	for i, val := range results {
		if val != "" {
			online = append(online, friendIDs[i])
		}
	}
	return online, nil
}

func NotifyFriendsOnline(ctx context.Context, hub *Hub, pubsub *PubSubService, friendIDs []string, event OutgoingMessage) {
	for _, fid := range friendIDs {
		sent := hub.SendToUser(ctx, fid, event)
		if !sent {
			if err := pubsub.PublishToUser(ctx, fid, event); err != nil {
				slog.ErrorContext(ctx, "pubsub publish failed", "err", err, "targetUserID", fid)
			}
		}
	}
}
