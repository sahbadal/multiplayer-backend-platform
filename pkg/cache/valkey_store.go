package cache

import (
	"context"
	"strings"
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

func (v *valkeySessionStore) MGet(ctx context.Context, keys ...string) ([]string, error) {
	cmd := v.client.B().Mget().Key(keys...).Build()
	return v.client.Do(ctx, cmd).AsStrSlice()
}

func (v *valkeySessionStore) Publish(ctx context.Context, channel, message string) error {
	cmd := v.client.B().Publish().Channel(channel).Message(message).Build()
	return v.client.Do(ctx, cmd).Error()
}

func (v *valkeySessionStore) Subscribe(ctx context.Context, channel string, handler func(string)) error {
	return v.client.Receive(ctx, v.client.B().Subscribe().Channel(channel).Build(), func(msg valkey.PubSubMessage) {
		handler(msg.Message)
	})
}

func (v *valkeySessionStore) ZAdd(ctx context.Context, key string, score float64, member string) error {
	cmd := v.client.B().Zadd().Key(key).ScoreMember().ScoreMember(score, member).Build()
	return v.client.Do(ctx, cmd).Error()
}

func (v *valkeySessionStore) ZRem(ctx context.Context, key string, members ...string) error {
	cmd := v.client.B().Zrem().Key(key).Member(members...).Build()
	return v.client.Do(ctx, cmd).Error()
}

// ZRemCount removes members and returns how many were actually removed.
func (v *valkeySessionStore) ZRemCount(ctx context.Context, key string, members ...string) (int64, error) {
	cmd := v.client.B().Zrem().Key(key).Member(members...).Build()
	return v.client.Do(ctx, cmd).AsInt64()
}

func (v *valkeySessionStore) ZCard(ctx context.Context, key string) (int64, error) {
	cmd := v.client.B().Zcard().Key(key).Build()
	return v.client.Do(ctx, cmd).AsInt64()
}

func (v *valkeySessionStore) ZRangeWithScores(ctx context.Context, key string) ([]valkey.ZScore, error) {
	cmd := v.client.B().Zrange().Key(key).Min("-inf").Max("+inf").Byscore().Withscores().Build()
	return v.client.Do(ctx, cmd).AsZScores()
}

func (v *valkeySessionStore) ZExists(ctx context.Context, key string, member string) (bool, error) {
	cmd := v.client.B().Zscore().Key(key).Member(member).Build()
	result := v.client.Do(ctx, cmd)
	_, err := result.AsFloat64()
	if err != nil {
		if strings.Contains(err.Error(), "nil") {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// SetNX sets key only if it does not exist. Returns true if it was set.
func (v *valkeySessionStore) SetNX(ctx context.Context, key, value string, ttl time.Duration) (bool, error) {
	cmd := v.client.B().Set().Key(key).Value(value).Nx().Ex(ttl).Build()
	err := v.client.Do(ctx, cmd).Error()
	if valkey.IsValkeyNil(err) {
		return false, nil // key already existed
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
