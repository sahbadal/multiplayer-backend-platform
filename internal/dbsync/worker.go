package dbsync

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
)

const profileCacheKey = "profile:%s"

// type QueueMessage struct {
// 	ID   string
// 	Body string
// }

type QueueMessage struct {
	ID            string
	Body          string
	ReceiptHandle string
}

type MessageQueue interface {
	Receive(ctx context.Context) ([]QueueMessage, error)
	Delete(ctx context.Context, msg QueueMessage) error
}

type Worker struct {
	queue MessageQueue
	repo  Repository
	cache cache.SessionStore
}

func NewWorker(queue MessageQueue, repo Repository, cache cache.SessionStore) *Worker {
	return &Worker{
		queue: queue,
		repo:  repo,
		cache: cache,
	}
}

func (w *Worker) Run(ctx context.Context) {
	slog.InfoContext(ctx, "db-sync-worker started")

	for {
		select {
		case <-ctx.Done():
			slog.InfoContext(ctx, "db-sync-worker stopped")
			return
		default:
			w.processBatch(ctx)
		}
	}
}

func (w *Worker) processBatch(ctx context.Context) {
	messages, err := w.queue.Receive(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		slog.ErrorContext(ctx, "queue receive failed", "err", err)
		return
	}

	for _, msg := range messages {
		w.processMessage(ctx, msg)
	}
}

func (w *Worker) processMessage(ctx context.Context, msg QueueMessage) {
	var result MatchResult
	if err := json.Unmarshal([]byte(msg.Body), &result); err != nil {
		slog.ErrorContext(ctx, "failed to decode match result",
			"messageID", msg.ID,
			"err", err,
		)
		return
	}

	processed, err := w.repo.IsMatchProcessed(ctx, result.MatchID)
	if err != nil {
		slog.ErrorContext(ctx, "idempotency check failed",
			"matchID", result.MatchID,
			"err", err,
		)
		return
	}

	if processed {
		slog.InfoContext(ctx, "match already processed, deleting message",
			"matchID", result.MatchID,
		)
		_ = w.queue.Delete(ctx, msg)
		return
	}

	if err := w.repo.SaveMatchResult(ctx, &result); err != nil {
		slog.ErrorContext(ctx, "save match result failed",
			"matchID", result.MatchID,
			"err", err,
		)
		return
	}

	for _, p := range result.Players {
		key := fmt.Sprintf(profileCacheKey, p.UserID)
		if err := w.cache.Delete(ctx, key); err != nil {
			slog.WarnContext(ctx, "profile cache invalidation failed",
				"userID", p.UserID,
				"err", err,
			)
		}
	}

	if err := w.queue.Delete(ctx, msg); err != nil {
		slog.ErrorContext(ctx, "queue delete failed",
			"messageID", msg.ID,
			"matchID", result.MatchID,
			"err", err,
		)
		return
	}

	slog.InfoContext(ctx, "match result processed",
		"matchID", result.MatchID,
		"players", len(result.Players),
	)
}
