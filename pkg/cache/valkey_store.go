package cache

import (
	"context"
	"time"

	"github.com/valkey-io/valkey-go"
)

type valkeySessionStore struct {
	client valkey.Client
}

func NewValkeyStore(client valkey.Client) SessionStore {
	return &valkeySessionStore{client: client}
}

var _ SessionStore = (*valkeySessionStore)(nil)

func (v *valkeySessionStore) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	cmd := v.client.B().Set().Key(key).Value(value).Ex(ttl).Build()
	return v.client.Do(ctx, cmd).Error()
}

func (v *valkeySessionStore) Get(ctx context.Context, key string) (string, error) {
	cmd := v.client.B().Get().Key(key).Build()
	return v.client.Do(ctx, cmd).ToString()
}

func (v *valkeySessionStore) Delete(ctx context.Context, keys ...string) error {
	cmd := v.client.B().Del().Key(keys...).Build()
	return v.client.Do(ctx, cmd).Error()
}

func (v *valkeySessionStore) Increment(ctx context.Context, key string) (int64, error) {
	cmd := v.client.B().Incr().Key(key).Build()
	return v.client.Do(ctx, cmd).AsInt64()
}

func (v *valkeySessionStore) Expire(ctx context.Context, key string, ttl time.Duration) error {
	cmd := v.client.B().Expire().Key(key).Seconds(int64(ttl.Seconds())).Build()
	return v.client.Do(ctx, cmd).Error()
}
