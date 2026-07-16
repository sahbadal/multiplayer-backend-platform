package social

import (
	"context"
	"fmt"

	"github.com/sahbadal/multiplayer-backend-platform/internal/notification"
)

type NotificationDelivery struct {
	hub    *Hub
	pubsub *PubSubService
}

func NewNotificationDelivery(
	hub *Hub,
	pubsub *PubSubService,
) *NotificationDelivery {
	return &NotificationDelivery{
		hub:    hub,
		pubsub: pubsub,
	}
}

var _ notification.Delivery = (*NotificationDelivery)(nil)

func (d *NotificationDelivery) Deliver(
	ctx context.Context,
	item *notification.Notification,
) error {
	if item == nil {
		return fmt.Errorf("notification is required")
	}

	event := NewOutgoing(EventNotificationCreated, item)

	if d.hub.SendToUser(ctx, item.UserID, event) {
		return nil
	}

	if err := d.pubsub.PublishToUser(ctx, item.UserID, event); err != nil {
		return fmt.Errorf("publish notification to user: %w", err)
	}

	return nil
}
