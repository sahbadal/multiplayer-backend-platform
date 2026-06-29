package social

import "fmt"

// Centralize Cache Keys to prevent typos
const (
	PrefixPresence          = "presence:%s"
	PrefixParty             = "party:%s"
	PrefixPartyMembers      = "party:%s:members"
	PrefixReadyCheck        = "match:ready:%s"
	ChannelWsEvents         = "ws:events"
	ChannelMatchmakerEvents = "matchmaker:events"
)

// Presence keys
func KeyPresence(userID string) string {
	return fmt.Sprintf(PrefixPresence, userID)
}

// Pub/Sub channel for cross-instance events
func KeyPubSubChannel() string {
	return ChannelWsEvents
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

func KeyMatchmakerEventsChannel() string {
	return ChannelMatchmakerEvents
}
