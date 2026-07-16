package notification

import "context"

// Delivery sends a persisted notification to an online user.
// Database remains the source of truth. Delivery is best-effort,
// so an offline user can fetch the notification later.
type Delivery interface {
	Deliver(ctx context.Context, notification *Notification) error
}
