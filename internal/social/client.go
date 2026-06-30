package social

import (
	"context"
	"log/slog"
	"time"

	"github.com/coder/websocket"
	config "github.com/sahbadal/multiplayer-backend-platform/config"
)

func NewClient(userID string, accessToken string, conn *websocket.Conn, hub *Hub, cfg *config.Config) *Client {
	return &Client{
		UserID:      userID,
		AccessToken: accessToken,
		conn:        conn,
		send:        make(chan []byte, cfg.WSSendBufferSize),
		hub:         hub,
		done:        make(chan struct{}),
		cfg:         *cfg,
	}
}

// Run starts read and write pumps — blocks until connection closes
func (c *Client) Run(connCtx context.Context, router *Router) {

	ctx, cancel := context.WithCancel(connCtx)
	defer func() {
		cancel()
		close(c.done)
	}()

	// Write pump in background
	go c.writePump(ctx)

	// Read pump blocks
	c.readPump(ctx, router)
}

// readPump reads incoming messages from the WebSocket connection
func (c *Client) readPump(ctx context.Context, router *Router) {
	defer func() {
		if r := recover(); r != nil {
			slog.ErrorContext(ctx, "readPump panic recovered",
				"userID", c.UserID, "panic", r)
		}
		c.hub.Unregister(ctx, c)
	}()

	for {
		_, data, err := c.conn.Read(ctx)
		if err != nil {
			if websocket.CloseStatus(err) == websocket.StatusNormalClosure ||
				websocket.CloseStatus(err) == websocket.StatusGoingAway {
				slog.InfoContext(ctx, "client disconnected normally", "userID", c.UserID)
			} else {
				slog.WarnContext(ctx, "read error", "userID", c.UserID, "err", err)
			}
			return
		}

		msg, err := DecodeIncoming(data, c.cfg.WSJSONMode)
		if err != nil {
			slog.WarnContext(ctx, "decode error", "userID", c.UserID, "err", err)
			continue
		}

		// Route the message
		router.Handle(ctx, c, msg)
	}
}

// writePump drains the send channel and writes to WebSocket
func (c *Client) writePump(ctx context.Context) {

	defer func() {
		if r := recover(); r != nil {
			slog.ErrorContext(ctx, "writePump panic recovered",
				"userID", c.UserID, "panic", r)
		}
	}()

	ticker := time.NewTicker(c.cfg.WSPingInterval)
	defer ticker.Stop()

	for {
		select {
		case data, ok := <-c.send:
			if !ok {
				// Hub closed the channel
				c.conn.Close(websocket.StatusNormalClosure, "server closing")
				return
			}

			writeCtx, cancel := context.WithTimeout(ctx, c.cfg.WSWriteTimeout)

			wsType := websocket.MessageBinary
			if c.cfg.WSJSONMode {
				wsType = websocket.MessageText
			}
			err := c.conn.Write(writeCtx, wsType, data)
			cancel()

			if err != nil {
				slog.WarnContext(ctx, "write error", "userID", c.UserID, "err", err)
				return
			}

		case <-ticker.C:
			// Send ping to keep connection alive
			ping := NewOutgoing(EventPing, nil)
			data, _ := EncodeOutgoing(ping, c.cfg.WSJSONMode)

			writeCtx, cancel := context.WithTimeout(ctx, c.cfg.WSWriteTimeout)

			wsType := websocket.MessageBinary
			if c.cfg.WSJSONMode {
				wsType = websocket.MessageText
			}
			err := c.conn.Write(writeCtx, wsType, data)
			cancel()

			if err != nil {
				slog.WarnContext(ctx, "ping failed", "userID", c.UserID, "err", err)
				return
			}

		case <-ctx.Done():
			return
		}
	}
}

// Done returns a channel that's closed when the connection ends
func (c *Client) Done() <-chan struct{} {
	return c.done
}

// Send queues a message to this client (non-blocking)
func (c *Client) Send(msg OutgoingMessage) {
	data, err := EncodeOutgoing(msg, c.cfg.WSJSONMode)
	if err != nil {
		slog.Error("marshal error", "err", err)
		return
	}

	select {
	case c.send <- data:
	default:
		slog.Warn("client send buffer full", "userID", c.UserID)
	}
}

// SendError sends an error event to the client
func (c *Client) SendError(message string) {
	c.Send(NewOutgoing(EventError, map[string]string{"message": message}))
}
