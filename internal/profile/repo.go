package profile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/georgysavva/scany/v2/pgxscan"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
	UpdateUsername(ctx context.Context, userID, username string) (*PlayerProfile, error)
	UpdateAvatarData(ctx context.Context, userID, avatarData string) (*PlayerProfile, error)
	CreatePlayerProfile(ctx context.Context, userID, username string) error
	CreatePlayerStats(ctx context.Context, userID string) error
	GetInventoryFiltered(ctx context.Context, userID, itemType string, equippedOnly bool, limit, offset int) ([]InventoryItem, error)
	GetInventoryItemByID(ctx context.Context, userID, inventoryItemID string) (*InventoryItem, error)
	EquipInventoryItem(ctx context.Context, userID, inventoryItemID string) (*InventoryItem, error)
	UnequipInventoryItem(ctx context.Context, userID, inventoryItemID string) (*InventoryItem, error)
	UseInventoryItem(ctx context.Context, userID, inventoryItemID string, quantity int) (int, error)
	GrantReward(ctx context.Context, userID string, req GrantRewardRequest) (*GrantRewardResponse, error)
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

func (r *postgresPlayerRepository) GetInventoryFiltered(ctx context.Context, userID, itemType string, equippedOnly bool, limit, offset int) ([]InventoryItem, error) {
	var items []InventoryItem
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	err := pgxscan.Select(ctx, r.db, &items, getInventoryFilteredQuery, userID, itemType, equippedOnly, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("get inventory filtered: %w", err)
	}
	return items, nil
}

func (r *postgresPlayerRepository) GetInventoryItemByID(ctx context.Context, userID, inventoryItemID string) (*InventoryItem, error) {
	var item InventoryItem
	err := pgxscan.Get(ctx, r.db, &item, getInventoryItemByIDQuery, inventoryItemID, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("inventory item not found")
	}
	if err != nil {
		return nil, fmt.Errorf("get inventory item: %w", err)
	}
	return &item, nil
}

func (r *postgresPlayerRepository) EquipInventoryItem(ctx context.Context, userID, inventoryItemID string) (*InventoryItem, error) {
	item, err := r.GetInventoryItemByID(ctx, userID, inventoryItemID)
	if err != nil {
		return nil, err
	}

	if item.Quantity <= 0 {
		return nil, fmt.Errorf("item quantity is zero, cannot equip")
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin equip tx: %w", err)
	}
	defer tx.Rollback(ctx)

	equipSlot := item.ItemType

	var meta map[string]any
	if len(item.Metadata) > 0 {
		if err := json.Unmarshal(item.Metadata, &meta); err == nil {
			if slot, ok := meta["equipSlot"].(string); ok && slot != "" {
				equipSlot = slot
			}
		}
	}

	if _, err := tx.Exec(ctx,
		`
	UPDATE inventory_items
	SET is_equipped = false
	WHERE user_id = $1
	AND COALESCE(metadata->>'equipSlot', item_type) = $2
	`,
		userID,
		equipSlot,
	); err != nil {
		return nil, fmt.Errorf("unequip same type: %w", err)
	}

	var equipped InventoryItem
	if err := pgxscan.Get(ctx, tx, &equipped, equipInventoryItemQuery, inventoryItemID, userID); err != nil {
		return nil, fmt.Errorf("equip inventory item: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit equip tx: %w", err)
	}

	return &equipped, nil
}

func (r *postgresPlayerRepository) UnequipInventoryItem(ctx context.Context, userID, inventoryItemID string) (*InventoryItem, error) {
	var item InventoryItem
	err := pgxscan.Get(ctx, r.db, &item, unequipInventoryItemQuery, inventoryItemID, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("inventory item not found")
	}
	if err != nil {
		return nil, fmt.Errorf("unequip inventory item: %w", err)
	}
	return &item, nil
}

func (r *postgresPlayerRepository) UseInventoryItem(ctx context.Context, userID, inventoryItemID string, quantity int) (int, error) {
	if quantity <= 0 {
		quantity = 1
	}

	item, err := r.GetInventoryItemByID(ctx, userID, inventoryItemID)
	if err != nil {
		return 0, err
	}
	if item.ItemType != "consumable" {
		return 0, fmt.Errorf("only consumable items can be used")
	}

	var remaining int
	err = r.db.QueryRow(ctx, decrementInventoryItemQuery, inventoryItemID, userID, quantity).Scan(&remaining)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("inventory item not found or insufficient quantity")
	}
	if err != nil {
		return 0, fmt.Errorf("use inventory item: %w", err)
	}

	if remaining <= 0 {
		_, _ = r.db.Exec(ctx, deleteEmptyInventoryItemQuery, inventoryItemID, userID)
	}

	return remaining, nil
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

func (r *postgresPlayerRepository) UpdateUsername(ctx context.Context, userID, username string) (*PlayerProfile, error) {
	var profile PlayerProfile
	err := pgxscan.Get(ctx, r.db, &profile, updateUsernameQuery, userID, username)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrProfileNotFound
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrUsernameTaken
		}
		return nil, fmt.Errorf("update username: %w", err)
	}
	return &profile, nil
}

func (r *postgresPlayerRepository) UpdateAvatarData(ctx context.Context, userID, avatarData string) (*PlayerProfile, error) {
	var profile PlayerProfile
	err := pgxscan.Get(ctx, r.db, &profile, updateAvatarDataQuery, userID, avatarData)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrProfileNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update avatar data: %w", err)
	}
	return &profile, nil
}

func (r *postgresPlayerRepository) GrantReward(ctx context.Context, userID string, req GrantRewardRequest) (*GrantRewardResponse, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin reward tx: %w", err)
	}
	defer tx.Rollback(ctx)

	rewardData := req.RewardData
	if rewardData == "" {
		rewardData = "{}"
	}

	var history RewardHistory
	if err := pgxscan.Get(
		ctx,
		tx,
		&history,
		insertRewardHistoryQuery,
		userID,
		req.Reason,
		req.SourceID,
		req.XP,
		req.Coins,
		req.Gems,
		req.Reputation,
		rewardData,
	); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrRewardAlreadyGranted
		}

		return nil, fmt.Errorf("insert reward history: %w", err)
	}

	var currentXP int64
	if err := tx.QueryRow(ctx, lockPlayerProfileForRewardQuery, userID).Scan(&currentXP); err != nil {
		return nil, fmt.Errorf("lock player profile: %w", err)
	}

	previousLevel := CalculateLevelFromXP(currentXP)
	newXP := currentXP + req.XP
	newLevel := CalculateLevelFromXP(newXP)

	var profile PlayerProfile
	if err := pgxscan.Get(ctx, tx, &profile,
		grantRewardProfileQuery,
		userID,
		req.XP,
		newLevel,
		req.Coins,
		req.Gems,
		req.Reputation,
	); err != nil {
		return nil, fmt.Errorf("grant profile reward: %w", err)
	}

	grantedItems := make([]InventoryItem, 0, len(req.Items))

	for _, rewardItem := range req.Items {
		metadata := rewardItem.Metadata
		if metadata == "" {
			metadata = "{}"
		}

		var item InventoryItem
		if err := pgxscan.Get(ctx, tx, &item,
			grantInventoryItemQuery,
			userID,
			rewardItem.ItemID,
			rewardItem.ItemType,
			metadata,
			rewardItem.Quantity,
		); err != nil {
			return nil, fmt.Errorf("grant inventory item: %w", err)
		}

		grantedItems = append(grantedItems, item)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit reward tx: %w", err)
	}

	return &GrantRewardResponse{
		Profile:       profile,
		GrantedItems:  grantedItems,
		Progression:   BuildProgression(profile.XP),
		LeveledUp:     newLevel > previousLevel,
		PreviousLevel: previousLevel,
	}, nil
}
