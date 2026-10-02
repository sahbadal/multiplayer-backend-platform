package matchmaker

import (
	"fmt"
	"time"
)

// JoinTicketIssuer creates per-player tickets that a game server verifies
// when a player connects. Implemented by middleware.S2STokenService.
type JoinTicketIssuer interface {
	IssueJoinTicket(matchID, userID string, ttl time.Duration) (string, error)
}

// issueJoinTickets returns one ticket per player, keyed by user ID.
func issueJoinTickets(
	issuer JoinTicketIssuer,
	matchID string,
	players []string,
	ttl time.Duration,
) (map[string]string, error) {
	if issuer == nil {
		return nil, fmt.Errorf("join ticket issuer is not configured")
	}

	tickets := make(map[string]string, len(players))
	for _, userID := range players {
		ticket, err := issuer.IssueJoinTicket(matchID, userID, ttl)
		if err != nil {
			return nil, fmt.Errorf("issue join ticket for %s: %w", userID, err)
		}
		tickets[userID] = ticket
	}
	return tickets, nil
}
