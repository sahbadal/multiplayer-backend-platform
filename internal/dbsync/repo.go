package dbsync

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	IsMatchProcessed(ctx context.Context, matchID string) (bool, error)
	SaveMatchResult(ctx context.Context, result *MatchResult) error
}

type postgresRepository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) Repository {
	return &postgresRepository{db: db}
}

func (r *postgresRepository) IsMatchProcessed(ctx context.Context, matchID string) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, isMatchProcessedQuery, matchID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check processed match: %w", err)
	}
	return exists, nil
}

func (r *postgresRepository) SaveMatchResult(ctx context.Context, result *MatchResult) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx,
		insertMatchResultQuery,
		result.MatchID,
		result.Mode,
		result.Region,
		result.EndedAt,
		len(result.Players),
	)
	if err != nil {
		return fmt.Errorf("insert match result: %w", err)
	}

	_, err = tx.Exec(ctx, insertProcessedMatchQuery, result.MatchID)
	if err != nil {
		return fmt.Errorf("insert processed match: %w", err)
	}

	eloPlayers, err := loadEloPlayers(ctx, tx, result)
	if err != nil {
		return err
	}
	deltas := eloDeltas(eloPlayers)

	for _, p := range result.Players {
		if _, err := tx.Exec(ctx, updatePlayerProfileQuery,
			p.UserID,
			p.XPEarned,
			p.CoinsEarned,
		); err != nil {
			return fmt.Errorf("update profile for %s: %w", p.UserID, err)
		}

		if _, err := tx.Exec(ctx, updatePlayerStatsQuery,
			p.UserID,
			p.QuestsDone,
			p.DistanceKM,
			p.PlaytimeMins,
			p.LastLocation,
		); err != nil {
			return fmt.Errorf("update stats for %s: %w", p.UserID, err)
		}

		mmrDelta := deltas[p.UserID]

		switch result.Mode {
		case "ranked":
			if _, err := tx.Exec(ctx, updateRankedMMRQuery, p.UserID, mmrDelta); err != nil {
				return fmt.Errorf("update ranked mmr for %s: %w", p.UserID, err)
			}
		default:
			if _, err := tx.Exec(ctx, updateCasualMMRQuery, p.UserID, mmrDelta); err != nil {
				return fmt.Errorf("update casual mmr for %s: %w", p.UserID, err)
			}
		}

		for _, item := range p.Loot {
			metadata := item.Metadata
			if metadata == "" {
				metadata = "{}"
			}

			if _, err := tx.Exec(ctx, upsertInventoryItemQuery,
				p.UserID,
				item.ItemID,
				item.ItemType,
				metadata,
				item.Quantity,
			); err != nil {
				return fmt.Errorf("upsert loot for %s item %s: %w", p.UserID, item.ItemID, err)
			}
		}
	}

	return tx.Commit(ctx)
}
