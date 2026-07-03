package matchmaker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	config "github.com/sahbadal/multiplayer-backend-platform/config"
	"github.com/valkey-io/valkey-go"
)

func init() {
	slog.SetDefault(
		slog.New(
			slog.NewTextHandler(io.Discard, nil),
		),
	)
}

type fakeStore struct {
	zsets     map[string]map[string]float64
	published []string
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		zsets: make(map[string]map[string]float64),
	}
}

func (f *fakeStore) ZAdd(ctx context.Context, key string, score float64, member string) error {
	if f.zsets[key] == nil {
		f.zsets[key] = make(map[string]float64)
	}
	f.zsets[key][member] = score
	return nil
}

func (f *fakeStore) ZRem(ctx context.Context, key string, members ...string) error {
	for _, m := range members {
		delete(f.zsets[key], m)
	}
	return nil
}

func (f *fakeStore) ZRangeWithScores(ctx context.Context, key string) ([]valkey.ZScore, error) {
	var out []valkey.ZScore
	for member, score := range f.zsets[key] {
		out = append(out, valkey.ZScore{
			Member: member,
			Score:  score,
		})
	}
	return out, nil
}

func (f *fakeStore) ZCard(ctx context.Context, key string) (int64, error) {
	return int64(len(f.zsets[key])), nil
}

func (f *fakeStore) ZExists(ctx context.Context, key string, member string) (bool, error) {
	_, ok := f.zsets[key][member]
	return ok, nil
}

func (f *fakeStore) Publish(ctx context.Context, channel, message string) error {
	f.published = append(f.published, message)
	return nil
}

type fakeProvisioner struct {
	fail bool
}

func (f *fakeProvisioner) Provision(ctx context.Context, req ProvisionRequest) (*ServerHandle, error) {
	if f.fail {
		return nil, errors.New("provision failed")
	}
	return &ServerHandle{
		ServerID: "server-1",
		IP:       "127.0.0.1",
		Port:     7777,
		S2SToken: "test-token",
	}, nil
}

func (f *fakeProvisioner) Deprovision(ctx context.Context, serverID string) error {
	return nil
}

func testService(store *fakeStore, provisioner GameServerProvisioner) *MatchmakingService {
	cfg := &config.Config{
		MatchmakerModes:       []string{"casual", "ranked"},
		PlayersPerMatch:       2,
		MaxSkillDiff:          100,
		MatchCheckInterval:    time.Second,
		MatchProvisionTimeout: time.Second,
	}
	return NewMatchmakingService(store, cfg, provisioner)
}

func TestJoinQueue_AddsPlayer(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})

	alreadyQueued, size, err := svc.JoinQueue(ctx, "user-1", "casual", "local", 1200, "", nil)
	if err != nil {
		t.Fatalf("JoinQueue failed: %v", err)
	}

	if alreadyQueued {
		t.Fatal("expected alreadyQueued=false")
	}
	if size != 1 {
		t.Fatalf("expected queue size 1, got %d", size)
	}

	entry := NewSoloQueueEntry("user-1")
	member, err := entry.MarshalMember()
	if err != nil {
		t.Fatalf("marshal member: %v", err)
	}

	score := store.zsets[KeyMatchQueue("casual", "local")][member]
	if score != 1200 {
		t.Fatalf("expected score 1200, got %v", score)
	}
}

func TestJoinQueue_DuplicatePlayer(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})

	_, _, _ = svc.JoinQueue(ctx, "user-1", "casual", "local", 1200, "", nil)

	alreadyQueued, size, err := svc.JoinQueue(ctx, "user-1", "casual", "local", 1300, "", nil)
	if err != nil {
		t.Fatalf("JoinQueue duplicate failed: %v", err)
	}

	if !alreadyQueued {
		t.Fatal("expected alreadyQueued=true")
	}
	if size != 1 {
		t.Fatalf("expected queue size 1, got %d", size)
	}

	entry := NewSoloQueueEntry("user-1")
	member, err := entry.MarshalMember()
	if err != nil {
		t.Fatalf("marshal member: %v", err)
	}

	score := store.zsets[KeyMatchQueue("casual", "local")][member]
	if score != 1200 {
		t.Fatalf("duplicate should not overwrite score, got %v", score)
	}
}

func TestLeaveQueue_RemovesPlayer(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})

	_, _, _ = svc.JoinQueue(ctx, "user-1", "casual", "local", 1200, "", nil)

	if err := svc.LeaveQueue(ctx, "user-1", "casual", "local", "", nil); err != nil {
		t.Fatalf("LeaveQueue failed: %v", err)
	}

	entry := NewSoloQueueEntry("user-1")
	member, err := entry.MarshalMember()
	if err != nil {
		t.Fatalf("marshal member: %v", err)
	}

	exists, _ := store.ZExists(ctx, KeyMatchQueue("casual", "local"), member)
	if exists {
		t.Fatal("expected user removed from queue")
	}
}

func TestTryMatch_NotEnoughPlayers(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})

	_, _, _ = svc.JoinQueue(ctx, "user-1", "casual", "local", 1200, "", nil)

	svc.tryMatch(ctx, "casual", "local")

	if len(store.published) != 0 {
		t.Fatal("expected no match event published")
	}
}

func TestTryMatch_CreatesMatchAndPublishesEvent(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})

	_, _, _ = svc.JoinQueue(ctx, "user-1", "casual", "local", 1200, "", nil)
	_, _, _ = svc.JoinQueue(ctx, "user-2", "casual", "local", 1250, "", nil)

	svc.tryMatch(ctx, "casual", "local")

	if len(store.published) != 1 {
		t.Fatalf("expected 1 published event, got %d", len(store.published))
	}

	if len(store.zsets[KeyMatchQueue("casual", "local")]) != 0 {
		t.Fatal("expected matched players removed from queue")
	}

	var envelope matchAnnouncement
	if err := json.Unmarshal([]byte(store.published[0]), &envelope); err != nil {
		t.Fatalf("invalid published JSON: %v", err)
	}

	if envelope.Event.Mode != "casual" {
		t.Fatalf("expected mode casual, got %s", envelope.Event.Mode)
	}
	if envelope.Event.Region != "local" {
		t.Fatalf("expected region local, got %s", envelope.Event.Region)
	}
	if envelope.Event.ServerAddr != "127.0.0.1:7777" {
		t.Fatalf("unexpected server addr: %s", envelope.Event.ServerAddr)
	}
	if len(envelope.TargetUserIDs) != 2 {
		t.Fatalf("expected 2 target users, got %d", len(envelope.TargetUserIDs))
	}
}

func TestTryMatch_RespectsSkillDifference(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{})

	_, _, _ = svc.JoinQueue(ctx, "user-low", "casual", "local", 1000, "", nil)
	_, _, _ = svc.JoinQueue(ctx, "user-high", "casual", "local", 1500, "", nil)

	svc.tryMatch(ctx, "casual", "local")

	if len(store.published) != 0 {
		t.Fatal("expected no match when skill difference is too high")
	}

	if len(store.zsets[KeyMatchQueue("casual", "local")]) != 2 {
		t.Fatal("expected both players to remain queued")
	}
}

func TestTryMatch_RequeuesOriginalScoresOnProvisionFailure(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	svc := testService(store, &fakeProvisioner{fail: true})

	_, _, _ = svc.JoinQueue(ctx, "user-1", "casual", "local", 1200, "", nil)
	_, _, _ = svc.JoinQueue(ctx, "user-2", "casual", "local", 1250, "", nil)

	svc.tryMatch(ctx, "casual", "local")

	queue := store.zsets[KeyMatchQueue("casual", "local")]

	entry1 := NewSoloQueueEntry("user-1")
	member1, err := entry1.MarshalMember()
	if err != nil {
		t.Fatalf("marshal member1: %v", err)
	}

	entry2 := NewSoloQueueEntry("user-2")
	member2, err := entry2.MarshalMember()

	if queue[member1] != 1200 {
		t.Fatalf("expected user-1 original score 1200, got %v", queue["user-1"])
	}
	if queue[member2] != 1250 {
		t.Fatalf("expected user-2 original score 1250, got %v", queue["user-2"])
	}
	if len(store.published) != 0 {
		t.Fatal("expected no publish when provisioning fails")
	}
}
