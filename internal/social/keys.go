package social

import "fmt"

// Centralize Cache Keys to prevent typos
const (
	PrefixPresence     = "presence:%s"
	PrefixParty        = "party:%s"
	PrefixPartyMembers = "party:%s:members"
	PrefixMatchQueue   = "match:queue:%s:%s:%s"
	PrefixReadyCheck   = "match:ready:%s"
	ChannelWsEvents    = "ws:events"
)

// Presence keys
func KeyPresence(userID string) string {
	return fmt.Sprintf(PrefixPresence, userID)
}

// Pub/Sub channel for cross-instance events
func KeyPubSubChannel() string {
	return ChannelWsEvents
}

// Matchmaking queue key (sorted set — score = skill rating)
func KeyMatchQueue(mode, region, subMode string) string {
	return fmt.Sprintf(PrefixMatchQueue, mode, region, subMode)
}

// Ready check state tracker key
func KeyReadyCheck(matchToken string) string {
	return fmt.Sprintf(PrefixReadyCheck, matchToken)
}

// Party key
func KeyParty(partyID string) string {
	return fmt.Sprintf(PrefixParty, partyID)
}

// Party members set
func KeyPartyMembers(partyID string) string {
	return fmt.Sprintf(PrefixPartyMembers, partyID)
}
