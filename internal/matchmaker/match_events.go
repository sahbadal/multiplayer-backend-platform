package matchmaker

import (
	"context"
	"encoding/json"
	"log/slog"
)

// Announcement types published on ChannelMatchEvents. Social servers
// read the "type" field to decide how to handle each message.
const (
	AnnouncementMatchFound = "match.found"
	AnnouncementMatchEnded = "match.ended"
)

// MatchEndedEvent is the client-facing payload for a finished match.
type MatchEndedEvent struct {
	MatchID string `json:"matchId"`
	Mode    string `json:"mode"`
	Region  string `json:"region"`
}

type matchEndedAnnouncement struct {
	Type          string          `json:"type"`
	TargetUserIDs []string        `json:"targetUserIds"`
	Event         MatchEndedEvent `json:"event"`
}

// publishMatchEnded tells social servers that a match is over, so they can
// move players back to "online" and their parties back to "idle".
func (m *MatchmakingService) publishMatchEnded(ctx context.Context, server *ActiveGameServer) {
	envelope := matchEndedAnnouncement{
		Type:          AnnouncementMatchEnded,
		TargetUserIDs: server.Players,
		Event: MatchEndedEvent{
			MatchID: server.MatchID,
			Mode:    server.Mode,
			Region:  server.Region,
		},
	}

	data, err := json.Marshal(envelope)
	if err != nil {
		slog.ErrorContext(ctx, "failed to marshal match ended announcement", "matchID", server.MatchID, "err", err)
		return
	}

	if err := m.store.Publish(ctx, ChannelForMatchEvents(), string(data)); err != nil {
		slog.ErrorContext(ctx, "failed to publish match ended announcement", "matchID", server.MatchID, "err", err)
	}
}
