package profile

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/georgysavva/scany/v2/pgxscan"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrProfileNotFound = errors.New("player profile not found")
	ErrStatsNotFound   = errors.New("player stats not found")
)

// PlayerRepository interface
type PlayerRepository interface {
	GetPlayerProfile(ctx context.Context, userID string) (*ProfileData, error)
	GetPlayerStats(ctx context.Context, userID string) (*PlayerStats, error)
	GetInventory(ctx context.Context, userID string, limit, offset int) ([]InventoryItem, error)
	GetFriends(ctx context.Context, userID string, limit, offset int) ([]FriendInfo, error)
	UpdateLastLogin(ctx context.Context, userID string) (*time.Time, error)
	CreatePlayerProfile(ctx context.Context, userID, username string) error
	CreatePlayerStats(ctx context.Context, userID string) error
	GetMatchmakingStats(ctx context.Context, userID string) (*PlayerStats, error)
}

type postgresPlayerRepository struct {
	db *pgxpool.Pool
}

func NewPlayerRepository(db *pgxpool.Pool) PlayerRepository {
	return &postgresPlayerRepository{db: db}
}

// Ensure postgresPlayerRepository implements PlayerRepository at compile time.
var _ PlayerRepository = (*postgresPlayerRepository)(nil)

// GetPlayerProfile fetches the player_profiles row for a given userID.
// Returns ErrProfileNotFound if no row exists yet.
func (r *postgresPlayerRepository) GetPlayerProfile(ctx context.Context, userID string) (*ProfileData, error) {
	p := &ProfileData{}
	err := pgxscan.Get(ctx, r.db, p, getPlayerProfileQuery, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrProfileNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get player profile: %w", err)
	}
	return p, nil
}

// GetPlayerStats fetches the player_stats row for a given userID.
// Returns ErrStatsNotFound if no row exists yet.
func (r *postgresPlayerRepository) GetPlayerStats(ctx context.Context, userID string) (*PlayerStats, error) {
	s := &PlayerStats{}
	err := pgxscan.Get(ctx, r.db, s, getPlayerStatsQuery, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrStatsNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get player stats: %w", err)
	}
	return s, nil
}

// GetInventory fetches all inventory_items rows for a given userID.
// Returns an empty slice (not an error) if the player owns nothing yet.
func (r *postgresPlayerRepository) GetInventory(ctx context.Context, userID string, limit, offset int) ([]InventoryItem, error) {
	var items []InventoryItem

	// Set default limit if invalid value is provided
	if limit <= 0 {
		limit = 100
	}
	// pgxscan.Select handles rows.Next(), Scan, and Close automatically
	err := pgxscan.Select(ctx, r.db, &items, getInventoryQuery, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("get inventory: %w", err)
	}
	return items, nil
}

// GetFriends fetches accepted + pending friends with their username for UI.
func (r *postgresPlayerRepository) GetFriends(ctx context.Context, userID string, limit, offset int) ([]FriendInfo, error) {
	var friends []FriendInfo

	// Set default limit if invalid value is provided
	if limit <= 0 {
		limit = 100
	}

	err := pgxscan.Select(ctx, r.db, &friends, getFriendsQuery, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("get friends: %w", err)
	}
	return friends, nil
}

// UpdateLastLogin stamps last_login_at = NOW() on the profile row.
func (r *postgresPlayerRepository) UpdateLastLogin(ctx context.Context, userID string) (*time.Time, error) {
	var lastLoginAt time.Time
	err := r.db.QueryRow(ctx, updateLastLoginQuery, userID).Scan(&lastLoginAt)
	if err != nil {
		return nil, fmt.Errorf("update last login: %w", err)
	}
	return &lastLoginAt, nil
}

// CreatePlayerProfile inserts a new row in player_profiles for a new user.
func (r *postgresPlayerRepository) CreatePlayerProfile(ctx context.Context, userID, username string) error {
	_, err := r.db.Exec(ctx, createPlayerProfileQuery, userID, username)
	return err
}

// CreatePlayerStats inserts a new row in player_stats for a new user.
func (r *postgresPlayerRepository) CreatePlayerStats(ctx context.Context, userID string) error {
	_, err := r.db.Exec(ctx, createPlayerStatsQuery, userID)
	return err
}

func (r *postgresPlayerRepository) GetMatchmakingStats(ctx context.Context, userID string) (*PlayerStats, error) {
	s := &PlayerStats{}
	err := pgxscan.Get(ctx, r.db, s, getMatchmakingStatsQuery, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrStatsNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get matchmaking stats: %w", err)
	}
	return s, nil
}
