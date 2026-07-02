package social

import "time"

const (
	PresenceStatusOnline   = "online"
	PresenceStatusAway     = "away"
	PresenceStatusBusy     = "busy"
	PresenceStatusQueueing = "queueing"
	PresenceStatusPlaying  = "playing"
)

type PresenceSession struct {
	UserID          string `json:"userId"`
	Status          string `json:"status"`
	ConnectionID    string `json:"connectionId"`
	ServerID        string `json:"serverId"`
	ConnectedAt     int64  `json:"connectedAt"`
	LastHeartbeatAt int64  `json:"lastHeartbeatAt"`
}

func NewPresenceSession(userID, connectionID, serverID string) PresenceSession {
	now := time.Now().UnixMilli()

	return PresenceSession{
		UserID:          userID,
		Status:          PresenceStatusOnline,
		ConnectionID:    connectionID,
		ServerID:        serverID,
		ConnectedAt:     now,
		LastHeartbeatAt: now,
	}
}

func (s PresenceSession) RefreshHeartbeat() PresenceSession {
	s.LastHeartbeatAt = time.Now().UnixMilli()
	return s
}
