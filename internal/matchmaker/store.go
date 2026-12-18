package matchmaker

import (
	"context"

	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
	"github.com/valkey-io/valkey-go"
)

type MatchStore interface {
	cache.SessionStore

	ZAdd(ctx context.Context, key string, score float64, member string) error
	ZRem(ctx context.Context, key string, members ...string) error
	ZRemCount(ctx context.Context, key string, members ...string) (int64, error)
	ZRangeWithScores(ctx context.Context, key string) ([]valkey.ZScore, error)
	ZCard(ctx context.Context, key string) (int64, error)
	ZExists(ctx context.Context, key string, member string) (bool, error)
	Publish(ctx context.Context, channel, message string) error
}
