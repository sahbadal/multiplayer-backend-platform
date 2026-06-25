package social

import (
	"context"

	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
)

// WSStore extends the base SessionStore with WS-specific Valkey operations.
type WSStore interface {
	cache.SessionStore // embed base interface

	MGet(ctx context.Context, keys ...string) ([]string, error)
	Publish(ctx context.Context, channel, message string) error
	Subscribe(ctx context.Context, channel string, handler func(string)) error
}
