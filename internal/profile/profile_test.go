package profile

import (
	"context"
	"errors"
	"testing"
	"time"

	"aidanwoods.dev/go-paseto"
	"github.com/google/uuid"
	config "github.com/sahbadal/multiplayer-backend-platform/config"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/database"
)

func newTestService(t *testing.T) (*ProfileService, PlayerRepository) {
	t.Helper()

	cfg := &config.Config{
		DBUrl:           "postgres://postgres:password8541@localhost:5432/app_db?sslmode=disable",
		ValkeyAddr:      "localhost:6379",
		AccessPasetoKey: "707172737475767778797a7b7c7d7e7f808182838485868788898a8b8c8d8e8f",
		ProfileCacheTTL: 5 * time.Minute,
		DBMinConns:      2,
		DBMaxConns:      10,
		DBMaxConnIdle:   15 * time.Minute,
	}

	startupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dbPool, err := database.NewPostgres(startupCtx, cfg)
	if err != nil {
		t.Skip("Skipping: Postgres not available")
		return nil, nil
	}
	t.Cleanup(func() {
		// truncate all meta tables after each test — users first due to FK cascade
		dbPool.Exec(context.Background(),
			"TRUNCATE users, player_profiles, player_stats, inventory_items, friends RESTART IDENTITY CASCADE",
		)
		dbPool.Close()
	})

	vk, err := database.NewValkey(startupCtx, cfg)
	if err != nil {
		t.Skip("Skipping: Valkey not available")
		return nil, nil
	}
	t.Cleanup(func() {
		vk.Do(context.Background(), vk.B().Flushdb().Build())
		vk.Close()
	})

	accessKey, err := paseto.V4SymmetricKeyFromHex(cfg.AccessPasetoKey)
	if err != nil {
		t.Fatalf("invalid paseto key: %v", err)
	}

	repo := NewPlayerRepository(dbPool)
	svc := NewProfileService(repo, cache.NewValkeyStore(vk), cfg.ProfileCacheTTL, accessKey)
	return svc, repo
}

// player_profiles has a FK on users.id, so a real user row is required before any meta operation.
// in production the identity server handles this — here we insert directly.
func createTestUser(t *testing.T, svc *ProfileService) string {
	t.Helper()
	userID := uuid.New().String()
	pgRepo := svc.repo.(*postgresPlayerRepository)
	_, err := pgRepo.db.Exec(context.Background(),
		"INSERT INTO users (id, email, first_name, last_name, dob) VALUES ($1, $2, $3, $4, $5)",
		userID, "test-"+userID+"@example.com", "Test", "User", "2000-01-01",
	)
	if err != nil {
		t.Fatalf("createTestUser failed: %v", err)
	}
	return userID
}

func TestLoadInitState_NewUser_AutoCreatesProfile(t *testing.T) {
	svc, repo := newTestService(t)
	ctx := context.Background()
	userID := createTestUser(t, svc)

	// confirm profile does not exist yet
	_, err := repo.GetPlayerProfile(ctx, userID)
	if !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("expected ErrProfileNotFound before init, got %v", err)
	}

	resp, err := svc.LoadInitState(ctx, userID)
	if err != nil {
		t.Fatalf("LoadInitState failed: %v", err)
	}
	if resp.Profile.UserID != userID {
		t.Errorf("user_id mismatch: got %s, want %s", resp.Profile.UserID, userID)
	}
}

func TestLoadInitState_NewUser_AutoCreatesStats(t *testing.T) {
	svc, repo := newTestService(t)
	ctx := context.Background()
	userID := createTestUser(t, svc)

	// confirm stats do not exist yet
	_, err := repo.GetPlayerStats(ctx, userID)
	if !errors.Is(err, ErrStatsNotFound) {
		t.Fatalf("expected ErrStatsNotFound before init, got %v", err)
	}

	if _, err = svc.LoadInitState(ctx, userID); err != nil {
		t.Fatalf("LoadInitState failed: %v", err)
	}

	stats, err := repo.GetPlayerStats(ctx, userID)
	if err != nil {
		t.Fatalf("stats not found in DB: %v", err)
	}
	if stats.UserID != userID {
		t.Errorf("stats user_id mismatch: got %s", stats.UserID)
	}
}

func TestLoadInitState_ExistingUser_ReturnsData(t *testing.T) {
	svc, repo := newTestService(t)
	ctx := context.Background()
	userID := createTestUser(t, svc)

	// pre-create profile and stats to simulate a returning user
	if err := repo.CreatePlayerProfile(ctx, userID, "test_player"); err != nil {
		t.Fatalf("CreatePlayerProfile failed: %v", err)
	}
	if err := repo.CreatePlayerStats(ctx, userID); err != nil {
		t.Fatalf("CreatePlayerStats failed: %v", err)
	}

	resp, err := svc.LoadInitState(ctx, userID)
	if err != nil {
		t.Fatalf("LoadInitState failed: %v", err)
	}
	if resp.Profile.Username != "test_player" {
		t.Errorf("username mismatch: got %s, want test_player", resp.Profile.Username)
	}
}

func TestLoadInitState_EmptyInventoryAndFriends_NotNil(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	userID := createTestUser(t, svc)

	resp, err := svc.LoadInitState(ctx, userID)
	if err != nil {
		t.Fatalf("LoadInitState failed: %v", err)
	}

	// proto repeated fields must be empty slice, not nil — else JSON serialization breaks
	if resp.Inventory == nil {
		t.Error("inventory should be empty slice, not nil")
	}
	if resp.Friends == nil {
		t.Error("friends should be empty slice, not nil")
	}
}

func TestLoadInitState_UpdatesLastLogin(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	userID := createTestUser(t, svc)

	resp, err := svc.LoadInitState(ctx, userID)
	if err != nil {
		t.Fatalf("LoadInitState failed: %v", err)
	}
	if resp.Profile.LastLoginAt == nil {
		t.Error("expected last_login_at to be set, got nil")
	}
}

func TestLoadInitState_CacheHit_ReturnsSameData(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	userID := createTestUser(t, svc)

	first, err := svc.LoadInitState(ctx, userID)
	if err != nil {
		t.Fatalf("first call failed: %v", err)
	}

	// second call should be served from cache
	second, err := svc.LoadInitState(ctx, userID)
	if err != nil {
		t.Fatalf("second call failed: %v", err)
	}
	if first.Profile.Username != second.Profile.Username {
		t.Errorf("cache mismatch: %s vs %s", first.Profile.Username, second.Profile.Username)
	}
}

func TestLoadInitState_AfterCacheInvalidate_FetchesFresh(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	userID := createTestUser(t, svc)

	if _, err := svc.LoadInitState(ctx, userID); err != nil {
		t.Fatalf("first call failed: %v", err)
	}

	if err := svc.InvalidateCache(ctx, userID); err != nil {
		t.Fatalf("InvalidateCache failed: %v", err)
	}

	// update DB directly to verify fresh fetch after invalidation
	pgRepo := svc.repo.(*postgresPlayerRepository)
	if _, err := pgRepo.db.Exec(ctx,
		"UPDATE player_profiles SET username = $1 WHERE user_id = $2",
		"updated_player", userID,
	); err != nil {
		t.Fatalf("direct DB update failed: %v", err)
	}

	resp, err := svc.LoadInitState(ctx, userID)
	if err != nil {
		t.Fatalf("second call failed: %v", err)
	}
	if resp.Profile.Username != "updated_player" {
		t.Errorf("expected updated_player, got %s", resp.Profile.Username)
	}
}
