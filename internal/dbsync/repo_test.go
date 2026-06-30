package dbsync

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	config "github.com/sahbadal/multiplayer-backend-platform/config"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/database"
)

func newTestRepo(t *testing.T) (*postgresRepository, string) {
	t.Helper()

	cfg := &config.Config{
		DBUrl:         "postgres://postgres:password8541@localhost:5432/app_db?sslmode=disable",
		DBMinConns:    2,
		DBMaxConns:    10,
		DBMaxConnIdle: 15 * time.Minute,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dbPool, err := database.NewPostgres(ctx, cfg)
	if err != nil {
		t.Skip("Skipping: Postgres not available")
	}

	t.Cleanup(func() {
		dbPool.Exec(context.Background(),
			"TRUNCATE users, player_profiles, player_stats, inventory_items, match_results, processed_matches RESTART IDENTITY CASCADE",
		)
		dbPool.Close()
	})

	repo := &postgresRepository{db: dbPool}

	userID := uuid.New().String()
	_, err = dbPool.Exec(ctx,
		"INSERT INTO users (id, email, first_name, last_name, dob) VALUES ($1, $2, $3, $4, $5)",
		userID,
		"test-"+userID+"@example.com",
		"Test",
		"User",
		"2000-01-01",
	)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}

	_, err = dbPool.Exec(ctx,
		"INSERT INTO player_profiles (user_id, username) VALUES ($1, $2)",
		userID,
		"player_"+userID[:6],
	)
	if err != nil {
		t.Fatalf("insert profile: %v", err)
	}

	_, err = dbPool.Exec(ctx,
		"INSERT INTO player_stats (user_id) VALUES ($1)",
		userID,
	)
	if err != nil {
		t.Fatalf("insert stats: %v", err)
	}

	return repo, userID
}

func TestRepository_SaveMatchResult_UpdatesPlayerProgress(t *testing.T) {
	ctx := context.Background()
	repo, userID := newTestRepo(t)

	result := &MatchResult{
		MatchID: uuid.New().String(),
		Mode:    "casual",
		Region:  "local",
		EndedAt: time.Now().Unix(),
		Players: []PlayerResult{
			{
				UserID:       userID,
				XPEarned:     100,
				CoinsEarned:  50,
				QuestsDone:   2,
				DistanceKM:   3.5,
				PlaytimeMins: 15,
				LastLocation: `{"x":10,"y":0,"z":5}`,
				Winner:       true,
				Loot: []LootItem{
					{
						ItemID:   "car_basic",
						ItemType: "car",
						Metadata: "{}",
						Quantity: 1,
					},
				},
			},
		},
	}

	if err := repo.SaveMatchResult(ctx, result); err != nil {
		t.Fatalf("SaveMatchResult failed: %v", err)
	}

	var xp int64
	var coins int64
	err := repo.db.QueryRow(ctx,
		"SELECT xp, coins FROM player_profiles WHERE user_id = $1",
		userID,
	).Scan(&xp, &coins)
	if err != nil {
		t.Fatalf("query profile: %v", err)
	}

	if xp != 100 {
		t.Fatalf("expected xp 100, got %d", xp)
	}
	if coins != 550 {
		t.Fatalf("expected coins 550, got %d", coins)
	}

	var questsDone int
	var distanceKM float64
	var playtimeMins int64
	var casualMMR float64

	err = repo.db.QueryRow(ctx,
		"SELECT quests_done, distance_km, playtime_mins, casual_mmr FROM player_stats WHERE user_id = $1",
		userID,
	).Scan(&questsDone, &distanceKM, &playtimeMins, &casualMMR)
	if err != nil {
		t.Fatalf("query stats: %v", err)
	}

	if questsDone != 2 {
		t.Fatalf("expected quests_done 2, got %d", questsDone)
	}
	if distanceKM != 3.5 {
		t.Fatalf("expected distance_km 3.5, got %f", distanceKM)
	}
	if playtimeMins != 15 {
		t.Fatalf("expected playtime_mins 15, got %d", playtimeMins)
	}
	if casualMMR != 1025 {
		t.Fatalf("expected casual_mmr 1025, got %f", casualMMR)
	}

	var itemQty int
	err = repo.db.QueryRow(ctx,
		"SELECT quantity FROM inventory_items WHERE user_id = $1 AND item_id = $2",
		userID,
		"car_basic",
	).Scan(&itemQty)
	if err != nil {
		t.Fatalf("query inventory: %v", err)
	}

	if itemQty != 1 {
		t.Fatalf("expected item quantity 1, got %d", itemQty)
	}

	var processed bool
	err = repo.db.QueryRow(ctx,
		"SELECT EXISTS(SELECT 1 FROM processed_matches WHERE match_id = $1)",
		result.MatchID,
	).Scan(&processed)
	if err != nil {
		t.Fatalf("query processed match: %v", err)
	}

	if !processed {
		t.Fatal("expected match to be marked as processed")
	}
}
