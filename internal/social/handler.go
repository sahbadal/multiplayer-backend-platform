package social

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/coder/websocket"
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
		OriginPatterns: h.cfg.AllowedOrigins,
	})
	if err != nil {
		slog.ErrorContext(reqCtx, "websocket upgrade failed", "err", err)
		return
	}

	authHeader := r.Header.Get("Authorization")
	accessToken := strings.TrimPrefix(authHeader, "Bearer ")

	client := NewClient(userID, accessToken, conn, h.hub, h.cfg)
	h.hub.Register(reqCtx, client)

	bgCtx := context.Background()

	// Mark the user as online in presence storage.
	if err := h.presence.SetOnline(bgCtx, userID); err != nil {
		slog.ErrorContext(bgCtx, "set online failed", "userID", userID, "err", err)
	}
	go h.notifyFriendsOnline(bgCtx, client)

	// Cleanup logic when the client disconnects.
	go func() {
		<-client.Done()

		offlineCtx, cancel := context.WithTimeout(context.Background(), h.cfg.StartupTimeout)
		defer cancel()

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
