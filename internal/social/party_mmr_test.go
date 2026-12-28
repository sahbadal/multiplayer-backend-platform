package social

import (
	"context"
	"math"
	"testing"
)

func TestGetAverageMMR(t *testing.T) {
	repo, _, _ := newTestInfra(t)
	pg := repo.(*postgresWSRepository)
	ctx := context.Background()

	strong := insertTestUser(t, repo)
	weak := insertTestUser(t, repo)
	newcomer := insertTestUser(t, repo) // no player_stats row yet

	if _, err := pg.db.Exec(ctx,
		`INSERT INTO player_stats (user_id, casual_mmr, ranked_mmr) VALUES ($1, 1400, 2000), ($2, 800, 1000)`,
		strong, weak,
	); err != nil {
		t.Fatalf("insert stats: %v", err)
	}

	cases := []struct {
		name  string
		users []string
		mode  string
		want  float64
	}{
		{"casual average", []string{strong, weak}, "casual", 1100},
		{"ranked average", []string{strong, weak}, "ranked", 1500},
		{"newcomer counts as 1000", []string{strong, weak, newcomer}, "casual", (1400.0 + 800 + 1000) / 3},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.GetAverageMMR(ctx, tc.users, tc.mode)
			if err != nil {
				t.Fatalf("GetAverageMMR: %v", err)
			}
			if math.Abs(got-tc.want) > 0.01 {
				t.Fatalf("got %.2f, want %.2f", got, tc.want)
			}
		})
	}

	if _, err := repo.GetAverageMMR(ctx, nil, "casual"); err == nil {
		t.Fatal("expected an error for an empty party")
	}
}
