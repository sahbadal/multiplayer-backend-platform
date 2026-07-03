package matchmaker

import (
	"encoding/json"
	"fmt"
)

const (
	QueueEntryTypeSolo  = "solo"
	QueueEntryTypeParty = "party"
)

type QueueEntry struct {
	Type      string   `json:"type"`
	LeaderID  string   `json:"leaderId"`
	PartyID   string   `json:"partyId,omitempty"`
	PlayerIDs []string `json:"playerIds"`
}

func NewSoloQueueEntry(userID string) QueueEntry {
	return QueueEntry{
		Type:      QueueEntryTypeSolo,
		LeaderID:  userID,
		PlayerIDs: []string{userID},
	}
}

func NewPartyQueueEntry(leaderID string, partyID string, playerIDs []string) QueueEntry {
	return QueueEntry{
		Type:      QueueEntryTypeParty,
		LeaderID:  leaderID,
		PartyID:   partyID,
		PlayerIDs: playerIDs,
	}
}

func (e QueueEntry) MarshalMember() (string, error) {
	if e.Type == "" {
		return "", fmt.Errorf("queue entry type is required")
	}
	if e.LeaderID == "" {
		return "", fmt.Errorf("queue entry leader id is required")
	}
	if len(e.PlayerIDs) == 0 {
		return "", fmt.Errorf("queue entry player ids are required")
	}

	data, err := json.Marshal(e)
	if err != nil {
		return "", err
	}

	return string(data), nil
}

func ParseQueueEntry(member string) (QueueEntry, error) {
	var entry QueueEntry
	if err := json.Unmarshal([]byte(member), &entry); err != nil {
		return QueueEntry{}, err
	}

	if entry.Type == "" || entry.LeaderID == "" || len(entry.PlayerIDs) == 0 {
		return QueueEntry{}, fmt.Errorf("invalid queue entry")
	}

	return entry, nil
}
