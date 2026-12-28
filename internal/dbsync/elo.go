package dbsync

import (
	"context"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
)

// eloK is the largest rating change one match can cause.
const eloK = 32.0

// defaultRating matches the player_stats column default.
const defaultRating = 1000.0

const selectRatingsForUpdateQuery = `
	SELECT user_id::text, casual_mmr, ranked_mmr
	FROM player_stats
	WHERE user_id = ANY($1::text[]::uuid[])
	FOR UPDATE`

type eloPlayer struct {
	UserID string
	Rating float64
	Winner bool
}

// eloDeltas returns the rating change for every player.
//
// Winners and losers are two teams rated by their average. The winning team
// gains K × (1 − expected win chance) and the losing team loses the same
// amount: an upset moves ratings a lot, an expected result barely at all.
// With no winner or no loser (a draw, or a one-team test match) nothing changes.
func eloDeltas(players []eloPlayer) map[string]float64 {
	deltas := make(map[string]float64, len(players))

	var winSum, loseSum float64
	var wins, losses int
	for _, p := range players {
		deltas[p.UserID] = 0
		if p.Winner {
			winSum += p.Rating
			wins++
		} else {
			loseSum += p.Rating
			losses++
		}
	}
	if wins == 0 || losses == 0 {
		return deltas
	}

	winAvg := winSum / float64(wins)
	loseAvg := loseSum / float64(losses)
	expectedWin := 1 / (1 + math.Pow(10, (loseAvg-winAvg)/400))
	change := math.Round(eloK*(1-expectedWin)*10) / 10

	for _, p := range players {
		if p.Winner {
			deltas[p.UserID] = change
		} else {
			deltas[p.UserID] = -change
		}
	}
	return deltas
}

// loadEloPlayers reads every player's current rating for the match mode and
// locks those rows until the transaction ends, so two results saved at the
// same time cannot both start from the same old rating.
func loadEloPlayers(ctx context.Context, tx pgx.Tx, result *MatchResult) ([]eloPlayer, error) {
	ids := make([]string, len(result.Players))
	for i, p := range result.Players {
		ids[i] = p.UserID
	}

	rows, err := tx.Query(ctx, selectRatingsForUpdateQuery, ids)
	if err != nil {
		return nil, fmt.Errorf("load ratings: %w", err)
	}
	defer rows.Close()

	ratings := make(map[string]float64, len(ids))
	for rows.Next() {
		var id string
		var casual, ranked float64
		if err := rows.Scan(&id, &casual, &ranked); err != nil {
			return nil, fmt.Errorf("scan rating: %w", err)
		}
		if result.Mode == "ranked" {
			ratings[id] = ranked
		} else {
			ratings[id] = casual
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read ratings: %w", err)
	}

	players := make([]eloPlayer, len(result.Players))
	for i, p := range result.Players {
		rating, ok := ratings[p.UserID]
		if !ok {
			rating = defaultRating
		}
		players[i] = eloPlayer{UserID: p.UserID, Rating: rating, Winner: p.Winner}
	}
	return players, nil
}
