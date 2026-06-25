package social

import (
	"context"
	"log/slog"
)

func NewHub(jsonMode bool) *Hub {
	return &Hub{
		clients:  make(map[string]*Client),
		jsonMode: jsonMode,
	}
}

// Register adds a client to the hub
func (h *Hub) Register(ctx context.Context, client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	// If same user reconnects, close old connection
	if existing, ok := h.clients[client.UserID]; ok {
		slog.WarnContext(ctx, "duplicate connection, closing old", "userID", client.UserID)
		close(existing.send)
	}

	h.clients[client.UserID] = client
	slog.InfoContext(ctx, "client registered", "userID", client.UserID)
}

func (h *Hub) Unregister(ctx context.Context, client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if existing, ok := h.clients[client.UserID]; ok && existing == client {
		delete(h.clients, client.UserID)
		client.closeOnce.Do(func() {
			close(client.send)
		})
		slog.InfoContext(ctx, "client unregistered", "userID", client.UserID)
	}
}

// SendToUser sends a message to a specific user if connected on this instance
func (h *Hub) SendToUser(ctx context.Context, userID string, msg OutgoingMessage) bool {
	h.mu.RLock()
	client, ok := h.clients[userID]
	h.mu.RUnlock()

	if !ok {
		return false
	}

	data, err := EncodeOutgoing(msg, h.jsonMode)
	if err != nil {
		slog.ErrorContext(ctx, "failed to marshal message", "err", err)
		return false
	}

	select {
	case client.send <- data:
		return true
	default:
		// send buffer full, drop message
		slog.WarnContext(ctx, "send buffer full, dropping message", "userID", userID)
		return false
	}
}

// SendToUsers sends to multiple users
func (h *Hub) SendToUsers(ctx context.Context, userIDs []string, msg OutgoingMessage) {
	for _, uid := range userIDs {
		h.SendToUser(ctx, uid, msg)
	}
}

// IsConnected checks if a user is connected on this instance
func (h *Hub) IsConnected(userID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, ok := h.clients[userID]
	return ok
}

// ConnectedCount returns total connections on this instance
func (h *Hub) ConnectedCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

func (h *Hub) Shutdown(ctx context.Context) {
	h.mu.Lock()
	defer h.mu.Unlock()

	slog.InfoContext(ctx, "shutting down hub", "connections", len(h.clients))
	for _, client := range h.clients {
		client.closeOnce.Do(func() {
			close(client.send)
		})
	}
	h.clients = make(map[string]*Client)
}
