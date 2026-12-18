// Command dummy-game-server is a stand-in for a real dedicated game server
// (Unity / Unreal / custom). It follows the same contract a real server must:
//
//  1. read its match from env vars set by the provisioner
//  2. "play" the match
//  3. submit the result to the persistence service (S2S auth)
//  4. tell the matchmaker the match is over (EndMatch, S2S auth)
//
// It does not accept player connections; it only simulates a match so the
// whole backend loop can be run and demoed locally.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	mmpb "github.com/sahbadal/multiplayer-backend-platform/pb/matchmaker"
	perpb "github.com/sahbadal/multiplayer-backend-platform/pb/persistence"
)

type matchConfig struct {
	MatchID         string
	Mode            string
	Region          string
	Players         []string
	S2SToken        string
	PersistenceAddr string
	MatchmakerAddr  string
	Duration        time.Duration
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil)).With("service", "dummy-game-server")
	slog.SetDefault(logger)

	cfg, err := loadMatchConfig(os.Getenv)
	if err != nil {
		slog.Error("invalid game server env", "err", err)
		os.Exit(1)
	}
	logger = logger.With("matchID", cfg.MatchID)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	slog.Info("match started", "mode", cfg.Mode, "region", cfg.Region, "players", len(cfg.Players), "duration", cfg.Duration)

	select {
	case <-time.After(cfg.Duration):
	case <-ctx.Done():
		slog.Warn("stopped before the match finished, no result submitted")
		return
	}

	authCtx := metadata.AppendToOutgoingContext(context.Background(), "authorization", "Bearer "+cfg.S2SToken)

	result := buildResult(cfg, time.Now(), rand.IntN)
	if err := submitResult(authCtx, cfg.PersistenceAddr, result); err != nil {
		// still end the match: players must not stay stuck in "playing"
		slog.Error("submit match result failed", "err", err)
	} else {
		slog.Info("match result submitted", "winner", winnerOf(result))
	}

	if err := endMatch(authCtx, cfg.MatchmakerAddr, cfg.MatchID); err != nil {
		slog.Error("end match failed", "err", err)
		os.Exit(1)
	}
	slog.Info("match ended")
}

func loadMatchConfig(getenv func(string) string) (matchConfig, error) {
	cfg := matchConfig{
		MatchID:         strings.TrimSpace(getenv("MATCH_ID")),
		Mode:            strings.TrimSpace(getenv("MATCH_MODE")),
		Region:          strings.TrimSpace(getenv("MATCH_REGION")),
		S2SToken:        strings.TrimSpace(getenv("S2S_TOKEN")),
		PersistenceAddr: envOr(getenv, "PERSISTENCE_GRPC_ADDR", "localhost:8084"),
		MatchmakerAddr:  envOr(getenv, "MATCHMAKER_GRPC_ADDR", "localhost:8083"),
		Duration:        20 * time.Second,
	}

	for _, id := range strings.Split(getenv("EXPECTED_PLAYERS"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			cfg.Players = append(cfg.Players, id)
		}
	}

	if raw := strings.TrimSpace(getenv("MATCH_DURATION")); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d < 0 {
			return cfg, fmt.Errorf("MATCH_DURATION must be a duration like 20s, got %q", raw)
		}
		cfg.Duration = d
	}

	var missing []string
	if cfg.MatchID == "" {
		missing = append(missing, "MATCH_ID")
	}
	if cfg.Mode == "" {
		missing = append(missing, "MATCH_MODE")
	}
	if cfg.Region == "" {
		missing = append(missing, "MATCH_REGION")
	}
	if cfg.S2SToken == "" {
		missing = append(missing, "S2S_TOKEN")
	}
	if len(cfg.Players) == 0 {
		missing = append(missing, "EXPECTED_PLAYERS")
	}
	if len(missing) > 0 {
		return cfg, fmt.Errorf("missing env: %s", strings.Join(missing, ", "))
	}
	return cfg, nil
}

// buildResult makes a plausible result: one random winner, small rewards
// (well under the persistence reward caps), no loot.
func buildResult(cfg matchConfig, endedAt time.Time, randIntN func(int) int) *perpb.MatchResultRequest {
	winner := randIntN(len(cfg.Players))
	playtime := int64(cfg.Duration.Minutes())
	if playtime < 1 {
		playtime = 1
	}

	players := make([]*perpb.PlayerResult, 0, len(cfg.Players))
	for i, userID := range cfg.Players {
		xp := int64(100 + randIntN(201))  // 100..300
		coins := int64(20 + randIntN(41)) // 20..60
		if i == winner {
			xp += 200
			coins += 50
		}
		players = append(players, &perpb.PlayerResult{
			UserId:       userID,
			XpEarned:     xp,
			CoinsEarned:  coins,
			PlaytimeMins: playtime,
			Winner:       i == winner,
		})
	}

	return &perpb.MatchResultRequest{
		MatchId: cfg.MatchID,
		Mode:    cfg.Mode,
		Region:  cfg.Region,
		EndedAt: endedAt.Unix(),
		Players: players,
	}
}

func submitResult(ctx context.Context, addr string, req *perpb.MatchResultRequest) error {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("connect persistence: %w", err)
	}
	defer conn.Close()
	client := perpb.NewPersistenceServiceClient(conn)

	return withRetry(ctx, "SubmitMatchResult", func(callCtx context.Context) error {
		_, err := client.SubmitMatchResult(callCtx, req)
		if status.Code(err) == codes.AlreadyExists {
			return nil // an earlier attempt already got through
		}
		return err
	})
}

func endMatch(ctx context.Context, addr, matchID string) error {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("connect matchmaker: %w", err)
	}
	defer conn.Close()
	client := mmpb.NewMatchmakerServiceClient(conn)

	return withRetry(ctx, "EndMatch", func(callCtx context.Context) error {
		_, err := client.EndMatch(callCtx, &mmpb.EndMatchRequest{MatchId: matchID})
		return err
	})
}

// withRetry retries transient failures (unavailable, timeouts, internal)
// up to 3 times with a growing pause. Rejections are returned right away.
func withRetry(ctx context.Context, name string, call func(context.Context) error) error {
	var err error
	for attempt := 1; attempt <= 3; attempt++ {
		callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err = call(callCtx)
		cancel()
		if err == nil {
			return nil
		}
		if !isTransient(err) {
			return err
		}
		slog.Warn("call failed, retrying", "call", name, "attempt", attempt, "err", err)
		time.Sleep(time.Duration(attempt) * time.Second)
	}
	return errors.Join(fmt.Errorf("%s failed after 3 attempts", name), err)
}

func isTransient(err error) bool {
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded, codes.Internal, codes.ResourceExhausted:
		return true
	}
	return false
}

func winnerOf(req *perpb.MatchResultRequest) string {
	for _, p := range req.Players {
		if p.Winner {
			return p.UserId
		}
	}
	return ""
}

func envOr(getenv func(string) string, key, fallback string) string {
	if v := strings.TrimSpace(getenv(key)); v != "" {
		return v
	}
	return fallback
}
