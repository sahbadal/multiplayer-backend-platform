package persistence

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sahbadal/multiplayer-backend-platform/internal/matchmaker"
	"github.com/valkey-io/valkey-go"
)

// fakeGuardStore mimics Valkey: missing keys return valkey.Nil.
type fakeGuardStore struct {
	values map[string]string
	getErr error
}

func newFakeGuardStore() *fakeGuardStore {
	return &fakeGuardStore{values: map[string]string{}}
}

func (f *fakeGuardStore) Get(ctx context.Context, key string) (string, error) {
	if f.getErr != nil {
		return "", f.getErr
	}
	v, ok := f.values[key]
	if !ok {
		return "", valkey.Nil
	}
	return v, nil
}

func (f *fakeGuardStore) SetNX(ctx context.Context, key, value string, ttl time.Duration) (bool, error) {
	if _, ok := f.values[key]; ok {
		return false, nil
	}
	f.values[key] = value
	return true, nil
}

func (f *fakeGuardStore) Delete(ctx context.Context, keys ...string) error {
	for _, k := range keys {
		delete(f.values, k)
	}
	return nil
}

func seedActiveServer(t *testing.T, store *fakeGuardStore, matchID string, players []string) {
	t.Helper()
	server, err := matchmaker.NewActiveGameServer(matchID, "casual", "local", players, &matchmaker.ServerHandle{
		ServerID: "server-1",
		Provider: matchmaker.ProviderLocal,
		IP:       "127.0.0.1",
		Port:     7777,
		S2SToken: "token",
	})
	if err != nil {
		t.Fatalf("NewActiveGameServer: %v", err)
	}
	data, _ := server.Marshal()
	store.values[matchmaker.KeyActiveServer(matchID)] = string(data)
}

func TestValkeyMatchGuard_GetActiveMatch_ReturnsRoster(t *testing.T) {
	store := newFakeGuardStore()
	seedActiveServer(t, store, "match-123", []string{"user-1", "user-2"})
	guard := NewValkeyMatchGuard(store)

	active, err := guard.GetActiveMatch(context.Background(), "match-123")
	if err != nil {
		t.Fatalf("GetActiveMatch: %v", err)
	}
	if active.Mode != "casual" || active.Region != "local" || len(active.Players) != 2 {
		t.Fatalf("unexpected active match: %+v", active)
	}
}

func TestValkeyMatchGuard_GetActiveMatch_Missing_ReturnsNotActive(t *testing.T) {
	guard := NewValkeyMatchGuard(newFakeGuardStore())

	_, err := guard.GetActiveMatch(context.Background(), "match-404")
	if !errors.Is(err, ErrMatchNotActive) {
		t.Fatalf("expected ErrMatchNotActive, got %v", err)
	}
}

func TestValkeyMatchGuard_GetActiveMatch_StoreError_IsNotNotActive(t *testing.T) {
	store := newFakeGuardStore()
	store.getErr = errors.New("connection refused")
	guard := NewValkeyMatchGuard(store)

	_, err := guard.GetActiveMatch(context.Background(), "match-123")
	if err == nil || errors.Is(err, ErrMatchNotActive) {
		t.Fatalf("infra errors must not look like 'match not active', got %v", err)
	}
}

func TestValkeyMatchGuard_ClaimResult_OnlyOnce(t *testing.T) {
	guard := NewValkeyMatchGuard(newFakeGuardStore())
	ctx := context.Background()

	first, err := guard.ClaimResult(ctx, "match-123")
	if err != nil || !first {
		t.Fatalf("first claim: claimed=%v err=%v", first, err)
	}

	second, err := guard.ClaimResult(ctx, "match-123")
	if err != nil || second {
		t.Fatalf("second claim must fail: claimed=%v err=%v", second, err)
	}

	if err := guard.ReleaseResult(ctx, "match-123"); err != nil {
		t.Fatalf("ReleaseResult: %v", err)
	}
	again, _ := guard.ClaimResult(ctx, "match-123")
	if !again {
		t.Fatal("claim should succeed again after release")
	}
}
