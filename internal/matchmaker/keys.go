package matchmaker

import "fmt"

const (
	PrefixMatchQueue   = "match:queue:%s:%s"
	PrefixActiveServer = "match:server:%s"
	PrefixQueueSince   = "match:queue_since:%s:%s"

	ChannelMatchEvents = "matchmaker:events"
)

// KeyMatchQueue returns the sorted-set key for a given game mode's queue.
func KeyMatchQueue(mode, region string) string {
	return fmt.Sprintf(PrefixMatchQueue, mode, region)
}

func KeyActiveServer(matchID string) string {
	return fmt.Sprintf(PrefixActiveServer, matchID)
}

// ChannelForMatchEvents returns the pub/sub channel social-server subscribes
// to for match-found notifications.
func ChannelForMatchEvents() string {
	return ChannelMatchEvents
}

// KeyQueueSince stores when each queue entry joined (score = unix seconds).
func KeyQueueSince(mode, region string) string {
	return fmt.Sprintf(PrefixQueueSince, mode, region)
}

// KeyActiveMatches tracks running matches (member = matchID, score = start
// time in unix seconds) so the reaper can find ones that never ended.
func KeyActiveMatches() string {
	return "match:active_matches"
}
