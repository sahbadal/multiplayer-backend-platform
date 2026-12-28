package matchmaker

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// matchReapInterval is how often the reaper looks for stale matches.
const matchReapInterval = 30 * time.Second

// trackActiveMatch records a running match with its start time.
func (m *MatchmakingService) trackActiveMatch(ctx context.Context, matchID string) {
	if err := m.store.ZAdd(ctx, KeyActiveMatches(), nowSeconds(), matchID); err != nil {
		slog.WarnContext(ctx, "failed to track active match", "matchID", matchID, "err", err)
	}
}

// untrackActiveMatch forgets a match that has ended.
func (m *MatchmakingService) untrackActiveMatch(ctx context.Context, matchID string) {
	if err := m.store.ZRem(ctx, KeyActiveMatches(), matchID); err != nil {
		slog.WarnContext(ctx, "failed to untrack active match", "matchID", matchID, "err", err)
	}
}

// RunMatchReaper ends matches whose game server never called EndMatch
// (it crashed, hung or lost its network) once they run longer than
// MATCH_MAX_DURATION. Without it, those players would stay "playing"
// until ACTIVE_GAME_SERVER_TTL expires.
func (m *MatchmakingService) RunMatchReaper(ctx context.Context) {
	ticker := time.NewTicker(matchReapInterval)
	defer ticker.Stop()
	slog.InfoContext(ctx, "match reaper started", "maxDuration", m.cfg.MatchMaxDuration)

	for {
		select {
		case <-ticker.C:
			m.reapStaleMatches(ctx, nowSeconds())
		case <-ctx.Done():
			slog.InfoContext(ctx, "match reaper stopped")
			return
		}
	}
}

// reapStaleMatches ends every tracked match that started before
// now - MATCH_MAX_DURATION and returns how many it ended.
func (m *MatchmakingService) reapStaleMatches(ctx context.Context, now float64) int {
	active, err := m.store.ZRangeWithScores(ctx, KeyActiveMatches())
	if err != nil {
		slog.WarnContext(ctx, "reaper failed to list active matches", "err", err)
		return 0
	}

	cutoff := now - m.cfg.MatchMaxDuration.Seconds()
	ended := 0

	for _, entry := range active {
		if entry.Score > cutoff {
			continue
		}
		matchID := entry.Member

		// claim the match: with several matchmaker instances, only the one
		// whose ZREM succeeds ends it
		removed, err := m.store.ZRemCount(ctx, KeyActiveMatches(), matchID)
		if err != nil || removed != 1 {
			continue
		}

		err = m.RemoveActiveGameServer(ctx, matchID)
		switch {
		case err == nil:
			ended++
			slog.WarnContext(ctx, "match ended by reaper: game server never called EndMatch",
				"matchID", matchID, "ageSeconds", int(now-entry.Score))
		case errors.Is(err, ErrActiveGameServerNotFound):
			// record already gone; nothing left to clean up
		default:
			slog.ErrorContext(ctx, "reaper failed to end match, retrying next round", "matchID", matchID, "err", err)
			if rqErr := m.store.ZAdd(ctx, KeyActiveMatches(), entry.Score, matchID); rqErr != nil {
				slog.ErrorContext(ctx, "reaper failed to re-track match", "matchID", matchID, "err", rqErr)
			}
		}
	}

	return ended
}
