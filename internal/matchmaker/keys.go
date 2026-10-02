package matchmaker

import "fmt"

const (
	PrefixMatchQueue   = "match:queue:%s:%s"
	PrefixActiveServer = "match:server:%s"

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
