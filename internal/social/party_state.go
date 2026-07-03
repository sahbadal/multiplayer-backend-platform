package social

const (
	PartyStateIdle       = "idle"
	PartyStateSearching  = "searching"
	PartyStateReadyCheck = "ready_check"
	PartyStatePlaying    = "playing"
)

func IsValidPartyState(state string) bool {
	switch state {
	case PartyStateIdle, PartyStateSearching, PartyStateReadyCheck, PartyStatePlaying:
		return true
	default:
		return false
	}
}
