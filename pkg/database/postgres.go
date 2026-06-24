package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	config "github.com/sahbadal/multiplayer-backend-platform/config"
)

func NewPostgres(ctx context.Context, cfg *config.Config) (*pgxpool.Pool, error) {

	dbConfig, err := pgxpool.ParseConfig(cfg.DBUrl)
	if err != nil {
		return nil, fmt.Errorf("invalid db url: %w", err)
	}

	// Tuning
	dbConfig.MinConns = cfg.DBMinConns
	dbConfig.MaxConns = cfg.DBMaxConns
	dbConfig.MaxConnIdleTime = cfg.DBMaxConnIdle
	dbConfig.HealthCheckPeriod = 1 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, dbConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create pool: %w", err)
	}

	// Immediate Ping to verify connectivity
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("db ping failed: %w", err)
	}

	return pool, nil
}
