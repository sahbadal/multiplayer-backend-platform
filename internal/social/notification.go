package social

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/sahbadal/multiplayer-backend-platform/internal/notification"
)

type NotificationHandler struct {
	service notification.Service
}

func NewNotificationHandler(service notification.Service) *NotificationHandler {
	return &NotificationHandler{
		service: service,
	}
}

type NotificationListPayload struct {
	UnreadOnly bool `json:"unreadOnly"`
	Limit      int  `json:"limit"`
	Offset     int  `json:"offset"`
}

type NotificationMarkReadPayload struct {
	NotificationID string `json:"notificationId"`
}

type NotificationListResultEvent struct {
	Items []notification.Notification `json:"items"`
}

type NotificationUnreadResultEvent struct {
	Count int64 `json:"count"`
}

type NotificationAllReadResultEvent struct {
	UpdatedCount int64 `json:"updatedCount"`
}

func (h *NotificationHandler) HandleList(
	ctx context.Context,
	client *Client,
	raw json.RawMessage,
) {
	var payload NotificationListPayload

	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &payload); err != nil {
			client.SendError("invalid notification.list payload")
			return
		}
	}

	items, err := h.service.List(ctx, notification.ListRequest{
		UserID:     client.UserID,
		UnreadOnly: payload.UnreadOnly,
		Limit:      payload.Limit,
		Offset:     payload.Offset,
	})
	if err != nil {
		slog.ErrorContext(ctx, "list notifications failed",
			"userID", client.UserID,
			"err", err,
		)
		client.SendError("failed to load notifications")
		return
	}

	client.Send(NewOutgoing(
		EventNotificationListResult,
		NotificationListResultEvent{Items: items},
	))
}

func (h *NotificationHandler) HandleUnreadCount(
	ctx context.Context,
	client *Client,
) {
	count, err := h.service.CountUnread(ctx, client.UserID)
	if err != nil {
		slog.ErrorContext(ctx, "count unread notifications failed",
			"userID", client.UserID,
			"err", err,
		)
		client.SendError("failed to count unread notifications")
		return
	}

	client.Send(NewOutgoing(
		EventNotificationUnreadResult,
		NotificationUnreadResultEvent{Count: count},
	))
}

func (h *NotificationHandler) HandleMarkRead(
	ctx context.Context,
	client *Client,
	raw json.RawMessage,
) {
	var payload NotificationMarkReadPayload

	if err := json.Unmarshal(raw, &payload); err != nil ||
		payload.NotificationID == "" {
		client.SendError("invalid notification.mark_read payload")
		return
	}

	item, err := h.service.MarkRead(
		ctx,
		client.UserID,
		payload.NotificationID,
	)
	if err != nil {
		slog.ErrorContext(ctx, "mark notification read failed",
			"userID", client.UserID,
			"notificationID", payload.NotificationID,
			"err", err,
		)
		client.SendError("failed to mark notification as read")
		return
	}

	client.Send(NewOutgoing(EventNotificationMarkedRead, item))
}

func (h *NotificationHandler) HandleMarkAllRead(
	ctx context.Context,
	client *Client,
) {
	updatedCount, err := h.service.MarkAllRead(ctx, client.UserID)
	if err != nil {
		slog.ErrorContext(ctx, "mark all notifications read failed",
			"userID", client.UserID,
			"err", err,
		)
		client.SendError("failed to mark notifications as read")
		return
	}

	client.Send(NewOutgoing(
		EventNotificationAllMarkedRead,
		NotificationAllReadResultEvent{
			UpdatedCount: updatedCount,
		},
	))
}
