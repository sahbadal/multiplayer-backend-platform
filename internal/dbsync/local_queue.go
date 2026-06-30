package dbsync

import (
	"context"
	"sync"
	"time"
)

type LocalQueue struct {
	mu       sync.Mutex
	messages []QueueMessage
}

func NewLocalQueue(messages []QueueMessage) *LocalQueue {
	return &LocalQueue{
		messages: messages,
	}
}

func (q *LocalQueue) Receive(ctx context.Context) ([]QueueMessage, error) {
	q.mu.Lock()
	defer q.mu.Unlock()

	if len(q.messages) == 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(500 * time.Millisecond):
			return nil, nil
		}
	}

	msgs := q.messages
	q.messages = nil
	return msgs, nil
}

func (q *LocalQueue) Delete(ctx context.Context, msg QueueMessage) error {
	return nil
}
