package social

import "context"

// WSManager interface for presence and messaging abstraction
type WSManager interface {
	SetOnline(ctx context.Context, userID string) error
	SetOffline(ctx context.Context, userID string) error
	GetOnlineFriends(ctx context.Context, friendIDs []string) ([]string, error)
	SendToUser(userID string, msg OutgoingMessage) bool
	PublishToUser(ctx context.Context, targetUserID string, event OutgoingMessage) error
	UpdatePartyState(ctx context.Context, partyID, state string) error
}
