package persistence

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/sahbadal/multiplayer-backend-platform/internal/matchmaker"
	"github.com/valkey-io/valkey-go"
)

// ErrMatchNotActive means there is no active game server record for the match:
// it never existed, already ended (EndMatch), or its TTL expired.
var ErrMatchNotActive = errors.New("match is not active")

// resultClaimTTL keeps the "result already submitted" marker long enough to
// outlive any retry of the same match result.
const resultClaimTTL = 24 * time.Hour

// ActiveMatch is the server-side truth about a running match,
// written by the matchmaker when the game server was provisioned.
type ActiveMatch struct {
	MatchID string
	Mode    string
	Region  string
	Players []string
}

// MatchGuard gives persistence what it needs to trust a submitted result.
type MatchGuard interface {
	// GetActiveMatch returns the roster for matchID or ErrMatchNotActive.
	GetActiveMatch(ctx context.Context, matchID string) (*ActiveMatch, error)
	// ClaimResult returns true only for the first caller per match.
	ClaimResult(ctx context.Context, matchID string) (bool, error)
	// ReleaseResult undoes a claim (used when publishing fails, so the game server can retry).
	ReleaseResult(ctx context.Context, matchID string) error
}

// GuardStore is the subset of the Valkey store the guard needs.
type GuardStore interface {
	Get(ctx context.Context, key string) (string, error)
	SetNX(ctx context.Context, key, value string, ttl time.Duration) (bool, error)
	Delete(ctx context.Context, keys ...string) error
}

type valkeyMatchGuard struct {
	store GuardStore
}

func NewValkeyMatchGuard(store GuardStore) MatchGuard {
	return &valkeyMatchGuard{store: store}
}

func keyResultSubmitted(matchID string) string {
	return "match:result_submitted:" + matchID
}

func (g *valkeyMatchGuard) GetActiveMatch(ctx context.Context, matchID string) (*ActiveMatch, error) {
	data, err := g.store.Get(ctx, matchmaker.KeyActiveServer(matchID))
	if err != nil {
		if valkey.IsValkeyNil(err) {
			return nil, ErrMatchNotActive
		}
		return nil, fmt.Errorf("load active match: %w", err)
	}

	server, err := matchmaker.ParseActiveGameServer(data)
	if err != nil {
		return nil, fmt.Errorf("parse active match: %w", err)
	}

	return &ActiveMatch{
		MatchID: server.MatchID,
		Mode:    server.Mode,
		Region:  server.Region,
		Players: server.Players,
	}, nil
}

func (g *valkeyMatchGuard) ClaimResult(ctx context.Context, matchID string) (bool, error) {
	claimed, err := g.store.SetNX(ctx, keyResultSubmitted(matchID), "1", resultClaimTTL)
	if err != nil {
		return false, fmt.Errorf("claim match result: %w", err)
	}
	return claimed, nil
}

func (g *valkeyMatchGuard) ReleaseResult(ctx context.Context, matchID string) error {
	if err := g.store.Delete(ctx, keyResultSubmitted(matchID)); err != nil {
		return fmt.Errorf("release match result: %w", err)
	}
	return nil
}
