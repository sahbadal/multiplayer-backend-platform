package dbsync

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
)

func init() {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
}

type fakeQueue struct {
	messages []QueueMessage
	deleted  []QueueMessage
	err      error
}

func (q *fakeQueue) Receive(ctx context.Context) ([]QueueMessage, error) {
	if q.err != nil {
		return nil, q.err
	}
	msgs := q.messages
	q.messages = nil
	return msgs, nil
}

func (q *fakeQueue) Delete(ctx context.Context, msg QueueMessage) error {
	q.deleted = append(q.deleted, msg)
	return nil
}

type fakeRepo struct {
	processed bool
	saved     bool
	saveErr   error
	checkErr  error
	lastMatch *MatchResult
}

func (r *fakeRepo) IsMatchProcessed(ctx context.Context, matchID string) (bool, error) {
	if r.checkErr != nil {
		return false, r.checkErr
	}
	return r.processed, nil
}

func (r *fakeRepo) SaveMatchResult(ctx context.Context, result *MatchResult) error {
	if r.saveErr != nil {
		return r.saveErr
	}
	r.saved = true
	r.lastMatch = result
	return nil
}

type fakeCache struct {
	deleted []string
}

func (c *fakeCache) Set(ctx context.Context, key string, value string, ttl time.Duration) error {
	return nil
}

func (c *fakeCache) Get(ctx context.Context, key string) (string, error) {
	return "", nil
}

func (c *fakeCache) Delete(ctx context.Context, keys ...string) error {
	c.deleted = append(c.deleted, keys...)
	return nil
}

func (c *fakeCache) Increment(ctx context.Context, key string) (int64, error) {
	return 1, nil
}

func (c *fakeCache) Expire(ctx context.Context, key string, ttl time.Duration) error {
	return nil
}

func validMatchResult() MatchResult {
	return MatchResult{
		MatchID: "match-123",
		Mode:    "casual",
		Region:  "local",
		EndedAt: 1782790000,
		Players: []PlayerResult{
			{
				UserID:      "user-1",
				XPEarned:    100,
				CoinsEarned: 50,
				Winner:      true,
			},
		},
	}
}

func matchMessage(t *testing.T, result MatchResult) QueueMessage {
	t.Helper()

	data, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}

	return QueueMessage{
		ID:   "msg-1",
		Body: string(data),
	}
}

func TestWorker_ProcessMessage_SavesAndDeletes(t *testing.T) {
	ctx := context.Background()
	queue := &fakeQueue{}
	repo := &fakeRepo{}
	cacheStore := &fakeCache{}

	worker := NewWorker(queue, repo, cacheStore)

	msg := matchMessage(t, validMatchResult())
	worker.processMessage(ctx, msg)

	if !repo.saved {
		t.Fatal("expected match result to be saved")
	}
	if len(queue.deleted) != 1 {
		t.Fatalf("expected message deleted, got %d", len(queue.deleted))
	}
	if len(cacheStore.deleted) != 1 {
		t.Fatalf("expected profile cache invalidated, got %d", len(cacheStore.deleted))
	}
	if cacheStore.deleted[0] != "profile:user-1" {
		t.Fatalf("unexpected cache key deleted: %s", cacheStore.deleted[0])
	}
}

func TestWorker_ProcessMessage_AlreadyProcessedDeletesMessage(t *testing.T) {
	ctx := context.Background()
	queue := &fakeQueue{}
	repo := &fakeRepo{processed: true}
	cacheStore := &fakeCache{}

	worker := NewWorker(queue, repo, cacheStore)

	msg := matchMessage(t, validMatchResult())
	worker.processMessage(ctx, msg)

	if repo.saved {
		t.Fatal("expected no save for already processed match")
	}
	if len(queue.deleted) != 1 {
		t.Fatalf("expected already processed message deleted, got %d", len(queue.deleted))
	}
}

func TestWorker_ProcessMessage_InvalidJSONDoesNotDelete(t *testing.T) {
	ctx := context.Background()
	queue := &fakeQueue{}
	repo := &fakeRepo{}
	cacheStore := &fakeCache{}

	worker := NewWorker(queue, repo, cacheStore)

	worker.processMessage(ctx, QueueMessage{
		ID:   "bad-msg",
		Body: "{bad-json",
	})

	if repo.saved {
		t.Fatal("expected no save for invalid json")
	}
	if len(queue.deleted) != 0 {
		t.Fatal("invalid json should not be deleted, let queue retry/DLQ handle it")
	}
}

func TestWorker_ProcessMessage_SaveFailureDoesNotDelete(t *testing.T) {
	ctx := context.Background()
	queue := &fakeQueue{}
	repo := &fakeRepo{saveErr: errors.New("db failed")}
	cacheStore := &fakeCache{}

	worker := NewWorker(queue, repo, cacheStore)

	msg := matchMessage(t, validMatchResult())
	worker.processMessage(ctx, msg)

	if len(queue.deleted) != 0 {
		t.Fatal("message should not be deleted when save fails")
	}
	if len(cacheStore.deleted) != 0 {
		t.Fatal("cache should not be invalidated when save fails")
	}
}
