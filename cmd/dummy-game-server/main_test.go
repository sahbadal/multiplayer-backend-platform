package main

import (
	"strings"
	"testing"
	"time"
)

func envFrom(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func validEnv() map[string]string {
	return map[string]string{
		"MATCH_ID":         "match-1",
		"MATCH_MODE":       "casual",
		"MATCH_REGION":     "local",
		"EXPECTED_PLAYERS": "u1, u2,u3",
		"S2S_TOKEN":        "token",
		"MATCH_DURATION":   "90s",
	}
}

func TestLoadMatchConfig_Valid(t *testing.T) {
	cfg, err := loadMatchConfig(envFrom(validEnv()))
	if err != nil {
		t.Fatalf("loadMatchConfig: %v", err)
	}
	if len(cfg.Players) != 3 || cfg.Players[1] != "u2" {
		t.Fatalf("players not parsed: %v", cfg.Players)
	}
	if cfg.Duration != 90*time.Second {
		t.Fatalf("expected 90s, got %s", cfg.Duration)
	}
	if cfg.PersistenceAddr != "localhost:8084" || cfg.MatchmakerAddr != "localhost:8083" {
		t.Fatal("expected default service addresses")
	}
}

func TestLoadMatchConfig_MissingEnv(t *testing.T) {
	env := validEnv()
	delete(env, "S2S_TOKEN")
	delete(env, "EXPECTED_PLAYERS")

	_, err := loadMatchConfig(envFrom(env))
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "S2S_TOKEN") || !strings.Contains(err.Error(), "EXPECTED_PLAYERS") {
		t.Fatalf("error must name every missing var, got %v", err)
	}
}

func TestBuildResult_OneWinnerAndEveryPlayerOnce(t *testing.T) {
	cfg, _ := loadMatchConfig(envFrom(validEnv()))
	pickSecond := func(n int) int {
		if n == len(cfg.Players) {
			return 1 // winner index
		}
		return 0
	}

	res := buildResult(cfg, time.Unix(1700000000, 0), pickSecond)

	if res.MatchId != "match-1" || res.Mode != "casual" || res.Region != "local" || res.EndedAt != 1700000000 {
		t.Fatalf("match fields not copied: %+v", res)
	}
	if len(res.Players) != 3 {
		t.Fatalf("expected 3 players, got %d", len(res.Players))
	}

	winners := 0
	for _, p := range res.Players {
		if p.Winner {
			winners++
			if p.UserId != "u2" {
				t.Fatalf("expected u2 to win, got %s", p.UserId)
			}
		}
		if p.XpEarned <= 0 || p.XpEarned > 5000 || p.CoinsEarned <= 0 || p.CoinsEarned > 2000 {
			t.Fatalf("rewards out of range for %s: xp=%d coins=%d", p.UserId, p.XpEarned, p.CoinsEarned)
		}
		if p.PlaytimeMins < 1 {
			t.Fatalf("playtime must be at least 1 minute, got %d", p.PlaytimeMins)
		}
	}
	if winners != 1 {
		t.Fatalf("expected exactly 1 winner, got %d", winners)
	}
}
