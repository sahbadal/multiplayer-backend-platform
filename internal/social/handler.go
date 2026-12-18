package social

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	config "github.com/sahbadal/multiplayer-backend-platform/config"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/middleware"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/utils"
)

type WSHandler struct {
	hub        *Hub
	router     *Router
	presence   *PresenceStore
	pubsub     *PubSubService
	matchmaker *MatchmakerClient
	repo       WSRepository
	cfg        *config.Config
}

func NewWSHandler(hub *Hub, router *Router, presence *PresenceStore, pubsub *PubSubService, repo WSRepository, cfg *config.Config, matchmaker *MatchmakerClient) *WSHandler {
	return &WSHandler{
		hub:        hub,
		router:     router,
		presence:   presence,
		pubsub:     pubsub,
		repo:       repo,
		cfg:        cfg,
		matchmaker: matchmaker,
	}
}

// ServeHTTP handles incoming WebSocket connections.
// It authenticates the user, upgrades the HTTP connection to WebSocket,
// registers the client with the hub, marks the user online, and ensures
// cleanup on disconnect.
func (h *WSHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	reqCtx := r.Context()

	// Authenticate request and get current user ID.
	userID, err := middleware.GetUserID(reqCtx)
	if err != nil {
		utils.WriteError(w, http.StatusUnauthorized, err, "Unauthorized")
		return
	}

	// Upgrade the HTTP request to a WebSocket connection.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: middleware.OriginHosts(h.cfg.AllowedOrigins),
		Subprotocols:   []string{middleware.WSSubprotocol},
	})
	if err != nil {
		slog.ErrorContext(reqCtx, "websocket upgrade failed", "err", err)
		return
	}

	conn.SetReadLimit(32 * 1024) // 32KB max per message

	accessToken := middleware.GetAccessToken(reqCtx)

	client := NewClient(userID, accessToken, conn, h.hub, h.cfg)
	h.hub.Register(reqCtx, client)

	bgCtx := context.Background()

	connectionID := uuid.NewString()

	session := NewPresenceSession(
		userID,
		connectionID,
		h.cfg.SocialServerID,
	)

	oldSession, existedBeforeConnect, err := h.presence.GetSession(bgCtx, userID)
	if err != nil {
		slog.WarnContext(bgCtx, "get previous presence session failed",
			"userID", userID,
			"err", err,
		)
	}

	if existedBeforeConnect && oldSession.Status != "" {
		session.Status = oldSession.Status
	}

	// Mark the user as online in presence storage.
	if err := h.presence.SetSession(bgCtx, session); err != nil {
		slog.ErrorContext(bgCtx, "set presence session failed", "userID", userID, "connectionID", connectionID, "serverID", h.cfg.SocialServerID, "err", err)
	}
	slog.InfoContext(bgCtx, "presence session created",
		"userID", userID,
		"connectionID", connectionID,
		"serverID", h.cfg.SocialServerID,
		"resumed", existedBeforeConnect,
	)

	if existedBeforeConnect {

		partyID, err := h.repo.GetUserCurrentParty(bgCtx, userID)
		if err != nil {
			slog.WarnContext(bgCtx, "get current party for session resume failed",
				"userID", userID,
				"err", err,
			)
		}

		client.Send(NewOutgoing(EventSessionResumed, SessionResumedEvent{
			UserID:       userID,
			ConnectionID: connectionID,
			Status:       session.Status,
			PartyID:      partyID,
		}))
	}

	go h.notifyFriendsOnline(bgCtx, client)

	// Cleanup logic when the client disconnects.
	go func() {
		<-client.Done()

		// Context must live longer than the grace timer so delayed cleanup can run.
		cleanupTimeout := h.cfg.WSReconnectGrace + h.cfg.ShutdownTimeout
		offlineCtx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()

		graceTimer := time.NewTimer(h.cfg.WSReconnectGrace)
		defer graceTimer.Stop()

		select {
		case <-graceTimer.C:
			if h.hub.IsConnected(userID) {
				slog.InfoContext(offlineCtx, "user reconnected during grace window, skipping offline cleanup",
					"userID", userID,
				)
				return
			}

			currentSession, exists, err := h.presence.GetSession(offlineCtx, userID)
			if err != nil {
				slog.WarnContext(offlineCtx, "failed to verify current presence session before offline cleanup",
					"userID", userID,
					"err", err,
				)
			} else if exists && currentSession.ConnectionID != "" && currentSession.ConnectionID != connectionID {
				slog.InfoContext(offlineCtx, "stale disconnect cleanup skipped, newer session active",
					"userID", userID,
					"oldConnectionID", connectionID,
					"newConnectionID", currentSession.ConnectionID,
				)
				return
			}

			if err := h.presence.SetOffline(offlineCtx, userID); err != nil {
				slog.ErrorContext(offlineCtx, "set offline failed", "userID", userID, "err", err)
			}

			if err := h.matchmaker.LeaveAllQueues(offlineCtx, userID); err != nil {
				slog.WarnContext(offlineCtx, "leave all matchmaking queues failed",
					"userID", userID,
					"err", err,
				)
			}

			h.notifyFriendsOffline(offlineCtx, client)

		case <-offlineCtx.Done():
			return
		}

	}()

	// Block here until the client disconnects.
	client.Run(r.Context(), h.router)
}

func (h *WSHandler) notifyFriendsOnline(ctx context.Context, client *Client) {
	friendIDs, err := h.repo.GetFriendIDs(ctx, client.UserID)
	if err != nil {
		slog.ErrorContext(ctx, "get friend ids failed", "err", err)
		return
	}

	event := NewOutgoing(EventFriendOnline, FriendOnlineEvent{
		UserID: client.UserID,
	})
	NotifyFriendsOnline(ctx, h.hub, h.pubsub, friendIDs, event)
}

func (h *WSHandler) notifyFriendsOffline(ctx context.Context, client *Client) {
	friendIDs, err := h.repo.GetFriendIDs(ctx, client.UserID)
	if err != nil {
		slog.ErrorContext(ctx, "get friend ids failed", "err", err)
		return
	}
	event := NewOutgoing(EventFriendOffline, FriendOfflineEvent{UserID: client.UserID})
	NotifyFriendsOnline(ctx, h.hub, h.pubsub, friendIDs, event)
}
