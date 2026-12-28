package social

import (
	"context"
	"errors"
	"fmt"
)

// Players without a player_stats row count as the default rating (1000),
// the same default the column has.
const getAverageMMRQuery = `
	SELECT AVG(COALESCE(
		CASE WHEN $2::text = 'ranked' THEN s.ranked_mmr ELSE s.casual_mmr END,
		1000))::double precision
	FROM unnest($1::text[]) AS m(user_id)
	LEFT JOIN player_stats s ON s.user_id = m.user_id::uuid`

// GetAverageMMR returns the average casual or ranked MMR of the given players.
// A party is queued with this value, so a high-rated leader cannot pull
// low-rated friends into high-rated matches.
func (r *postgresWSRepository) GetAverageMMR(ctx context.Context, userIDs []string, mode string) (float64, error) {
	if len(userIDs) == 0 {
		return 0, errors.New("no players to average")
	}

	var avg float64
	if err := r.db.QueryRow(ctx, getAverageMMRQuery, userIDs, mode).Scan(&avg); err != nil {
		return 0, fmt.Errorf("average mmr: %w", err)
	}
	return avg, nil
}
