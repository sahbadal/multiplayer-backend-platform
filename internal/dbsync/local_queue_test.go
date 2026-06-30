package dbsync

import (
	"context"
	"testing"
)

func TestLocalQueue_ReceiveReturnsMessages(t *testing.T) {
	queue := NewLocalQueue([]QueueMessage{
		{ID: "msg-1", Body: "hello"},
	})

	msgs, err := queue.Receive(context.Background())
	if err != nil {
		t.Fatalf("Receive failed: %v", err)
	}

	if len(msgs) != 1 {
		t.Fatalf("expected 1 message, got %d", len(msgs))
	}

	if msgs[0].ID != "msg-1" {
		t.Fatalf("expected msg-1, got %s", msgs[0].ID)
	}
}

func TestLocalQueue_ReceiveEmptiesQueue(t *testing.T) {
	queue := NewLocalQueue([]QueueMessage{
		{ID: "msg-1", Body: "hello"},
	})

	_, _ = queue.Receive(context.Background())
	msgs, err := queue.Receive(context.Background())
	if err != nil {
		t.Fatalf("Receive failed: %v", err)
	}

	if len(msgs) != 0 {
		t.Fatalf("expected empty queue, got %d", len(msgs))
	}
}
