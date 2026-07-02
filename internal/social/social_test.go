package social

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	config "github.com/sahbadal/multiplayer-backend-platform/config"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/database"
)

func init() {
	slog.SetDefault(
		slog.New(
			slog.NewTextHandler(io.Discard, nil),
		),
	)
}

// newTestInfra spins up real Postgres + Valkey connections for integration tests.
// Skips automatically if either service is unavailable (CI-friendly).
func newTestInfra(t *testing.T) (WSRepository, WSStore, *config.Config) {
	t.Helper()

	cfg := &config.Config{
		DBUrl:            "postgres://postgres:password8541@localhost:5432/app_db?sslmode=disable",
		ValkeyAddr:       "localhost:6379",
		AccessPasetoKey:  "707172737475767778797a7b7c7d7e7f808182838485868788898a8b8c8d8e8f",
		WSPresenceTTL:    5 * time.Minute,
		WSJSONMode:       true,
		WSSendBufferSize: 256,
		WSPingInterval:   30 * time.Second,
		WSWriteTimeout:   10 * time.Second,
		DBMinConns:       2,
		DBMaxConns:       10,
		DBMaxConnIdle:    15 * time.Minute,
	}

	startupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dbPool, err := database.NewPostgres(startupCtx, cfg)
	if err != nil {
		t.Skip("Skipping integration test: Postgres not available on localhost:5432")
		return nil, nil, nil
	}
	t.Cleanup(func() {
		dbPool.Exec(context.Background(),
			"TRUNCATE users, friends, parties, party_members RESTART IDENTITY CASCADE",
		)
		dbPool.Close()
	})

	vk, err := database.NewValkey(startupCtx, cfg)
	if err != nil {
		t.Skip("Skipping integration test: Valkey not available on localhost:6379")
		return nil, nil, nil
	}
	t.Cleanup(func() {
		vk.Do(context.Background(), vk.B().Flushdb().Build())
		vk.Close()
	})

	baseStore := cache.NewValkeyStore(vk)
	wsStore, ok := baseStore.(WSStore)
	if !ok {
		t.Fatal("valkey store does not implement WSStore")
	}

	repo := NewWSRepository(dbPool)
	return repo, wsStore, cfg
}

// insertTestUser directly inserts a minimal user row so FK constraints on
// friends/parties are satisfied. WS package doesn't own user creation.
func insertTestUser(t *testing.T, repo WSRepository) string {
	t.Helper()

	userID := uuid.New().String()
	pgRepo := repo.(*postgresWSRepository)
	_, err := pgRepo.db.Exec(context.Background(),
		"INSERT INTO users (id, email, first_name, last_name, dob) VALUES ($1, $2, $3, $4, $5)",
		userID,
		"ws-test-"+userID+"@example.com",
		"Test",
		"User",
		"2000-01-01",
	)
	if err != nil {
		t.Fatalf("insertTestUser failed: %v", err)
	}
	return userID
}

// newFakeClient builds a Client with a real send channel but no WS conn.
// Enough for Hub and Matchmaking tests that never touch the wire.
func newFakeClient(userID string, hub *Hub, cfg *config.Config) *Client {
	return &Client{
		UserID: userID,
		send:   make(chan []byte, cfg.WSSendBufferSize),
		hub:    hub,
		done:   make(chan struct{}),
		cfg:    *cfg,
	}
}

// drainSend reads one message from the client send channel with a short timeout.
// Returns nil if nothing arrives in time.
func drainSend(c *Client, timeout time.Duration) []byte {
	select {
	case data := <-c.send:
		return data
	case <-time.After(timeout):
		return nil
	}
}

// Hub Tests
func TestHub_RegisterAndIsConnected(t *testing.T) {
	hub := NewHub(true)
	cfg := &config.Config{WSSendBufferSize: 64, WSJSONMode: true}
	ctx := context.Background()

	userID := "user-hub-1"
	client := newFakeClient(userID, hub, cfg)

	hub.Register(ctx, client)

	if !hub.IsConnected(userID) {
		t.Error("expected user to be connected after Register")
	}
	if hub.ConnectedCount() != 1 {
		t.Errorf("expected 1 connection, got %d", hub.ConnectedCount())
	}
}

func TestHub_Unregister_RemovesClient(t *testing.T) {
	hub := NewHub(true)
	cfg := &config.Config{WSSendBufferSize: 64, WSJSONMode: true}
	ctx := context.Background()

	userID := "user-hub-2"
	client := newFakeClient(userID, hub, cfg)

	hub.Register(ctx, client)
	hub.Unregister(ctx, client)

	if hub.IsConnected(userID) {
		t.Error("expected user to be disconnected after Unregister")
	}
}

func TestHub_DuplicateRegister_ClosesOldConnection(t *testing.T) {
	hub := NewHub(true)
	cfg := &config.Config{WSSendBufferSize: 64, WSJSONMode: true}
	ctx := context.Background()

	userID := "user-hub-dup"
	first := newFakeClient(userID, hub, cfg)
	hub.Register(ctx, first)

	second := newFakeClient(userID, hub, cfg)
	hub.Register(ctx, second)

	// Old channel must be closed — reading from it should not block forever
	select {
	case _, open := <-first.send:
		if open {
			t.Error("expected old client send channel to be closed")
		}
	case <-time.After(100 * time.Millisecond):
		t.Error("timed out waiting for old client channel to close")
	}

	if !hub.IsConnected(userID) {
		t.Error("expected new client to be registered")
	}
}

func TestHub_SendToUser_DeliveredToChannel(t *testing.T) {
	hub := NewHub(true)
	cfg := &config.Config{WSSendBufferSize: 64, WSJSONMode: true}
	ctx := context.Background()

	userID := "user-hub-send"
	client := newFakeClient(userID, hub, cfg)
	hub.Register(ctx, client)

	msg := NewOutgoing(EventPong, nil)
	sent := hub.SendToUser(ctx, userID, msg)

	if !sent {
		t.Error("SendToUser returned false for a connected user")
	}

	data := drainSend(client, 100*time.Millisecond)
	if data == nil {
		t.Error("expected message in client send channel, got nothing")
	}
}

func TestHub_SendToUser_ReturnsFalseWhenNotConnected(t *testing.T) {
	hub := NewHub(true)
	ctx := context.Background()

	sent := hub.SendToUser(ctx, "nonexistent-user", NewOutgoing(EventPong, nil))
	if sent {
		t.Error("SendToUser should return false for a disconnected user")
	}
}

func TestHub_Shutdown_ClosesAllChannels(t *testing.T) {
	hub := NewHub(true)
	cfg := &config.Config{WSSendBufferSize: 64, WSJSONMode: true}
	ctx := context.Background()

	clients := make([]*Client, 3)
	for i := range clients {
		c := newFakeClient(fmt.Sprintf("user-shutdown-%d", i), hub, cfg)
		hub.Register(ctx, c)
		clients[i] = c
	}

	hub.Shutdown(ctx)

	if hub.ConnectedCount() != 0 {
		t.Errorf("expected 0 connections after shutdown, got %d", hub.ConnectedCount())
	}

	for i, c := range clients {
		select {
		case _, open := <-c.send:
			if open {
				t.Errorf("client %d send channel should be closed after shutdown", i)
			}
		case <-time.After(100 * time.Millisecond):
			t.Errorf("client %d channel did not close after shutdown", i)
		}
	}
}

// Presence Tests (require Valkey)

func TestPresence_SetOnline_IsOnline(t *testing.T) {
	_, wsStore, cfg := newTestInfra(t)
	ctx := context.Background()

	presence := NewPresenceStore(wsStore, cfg.WSPresenceTTL)
	userID := uuid.New().String()

	if err := presence.SetOnline(ctx, userID); err != nil {
		t.Fatalf("SetOnline failed: %v", err)
	}

	online, err := presence.IsOnline(ctx, userID)
	if err != nil {
		t.Fatalf("IsOnline failed: %v", err)
	}
	if !online {
		t.Error("expected user to be online after SetOnline")
	}
}

func TestPresence_SetOffline_IsOffline(t *testing.T) {
	_, wsStore, cfg := newTestInfra(t)
	ctx := context.Background()

	presence := NewPresenceStore(wsStore, cfg.WSPresenceTTL)
	userID := uuid.New().String()

	if err := presence.SetOnline(ctx, userID); err != nil {
		t.Fatalf("SetOnline failed: %v", err)
	}
	if err := presence.SetOffline(ctx, userID); err != nil {
		t.Fatalf("SetOffline failed: %v", err)
	}

	online, err := presence.IsOnline(ctx, userID)
	if err != nil {
		t.Fatalf("IsOnline failed: %v", err)
	}
	if online {
		t.Error("expected user to be offline after SetOffline")
	}
}

func TestPresence_IsOnline_UnknownUser_ReturnsFalse(t *testing.T) {
	_, wsStore, cfg := newTestInfra(t)
	ctx := context.Background()

	presence := NewPresenceStore(wsStore, cfg.WSPresenceTTL)

	online, err := presence.IsOnline(ctx, "ghost-user-"+uuid.New().String())
	if err != nil {
		t.Fatalf("IsOnline failed: %v", err)
	}
	if online {
		t.Error("expected unknown user to be offline")
	}
}

func TestPresence_GetOnlineFriends_FiltersCorrectly(t *testing.T) {
	_, wsStore, cfg := newTestInfra(t)
	ctx := context.Background()

	presence := NewPresenceStore(wsStore, cfg.WSPresenceTTL)

	onlineUser := uuid.New().String()
	offlineUser := uuid.New().String()

	if err := presence.SetOnline(ctx, onlineUser); err != nil {
		t.Fatalf("SetOnline failed: %v", err)
	}
	// offlineUser is never set online

	friends := []string{onlineUser, offlineUser}
	result, err := presence.GetOnlineFriends(ctx, friends)
	if err != nil {
		t.Fatalf("GetOnlineFriends failed: %v", err)
	}

	if len(result) != 1 || result[0] != onlineUser {
		t.Errorf("expected [%s], got %v", onlineUser, result)
	}
}

func TestSocial_HandleFriendAccept_NotifiesSender(t *testing.T) {
	repo, wsStore, cfg := newTestInfra(t)
	ctx := context.Background()

	hub := NewHub(cfg.WSJSONMode)
	pubsub := NewPubSubService(wsStore, hub)
	presence := NewPresenceStore(wsStore, cfg.WSPresenceTTL)
	handler := NewSocialHandler(hub, pubsub, presence, repo, wsStore, nil, nil)

	userA := insertTestUser(t, repo)
	userB := insertTestUser(t, repo)
	repo.InsertFriendRequest(ctx, userA, userB)

	clientA := newFakeClient(userA, hub, cfg)
	clientB := newFakeClient(userB, hub, cfg)
	hub.Register(ctx, clientA)
	hub.Register(ctx, clientB)

	payload, _ := json.Marshal(FriendAcceptPayload{FromUserID: userA})
	handler.HandleFriendAccept(ctx, clientB, payload)

	data := drainSend(clientA, 100*time.Millisecond)
	if data == nil {
		t.Error("expected userA to receive friend.accepted event")
	}
}

func TestPresence_GetOnlineFriends_EmptyInput_ReturnsNil(t *testing.T) {
	_, wsStore, cfg := newTestInfra(t)
	ctx := context.Background()

	presence := NewPresenceStore(wsStore, cfg.WSPresenceTTL)

	result, err := presence.GetOnlineFriends(ctx, []string{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != nil {
		t.Errorf("expected nil for empty input, got %v", result)
	}
}

func TestPresence_Refresh_ExtendsTTL(t *testing.T) {
	_, wsStore, cfg := newTestInfra(t)
	ctx := context.Background()

	presence := NewPresenceStore(wsStore, cfg.WSPresenceTTL)
	userID := uuid.New().String()

	if err := presence.SetOnline(ctx, userID); err != nil {
		t.Fatalf("SetOnline failed: %v", err)
	}
	// Refresh should not error even if key was just set
	if err := presence.Refresh(ctx, userID); err != nil {
		t.Fatalf("Refresh failed: %v", err)
	}

	online, err := presence.IsOnline(ctx, userID)
	if err != nil {
		t.Fatalf("IsOnline failed: %v", err)
	}
	if !online {
		t.Error("user should still be online after Refresh")
	}
}

// Social Repository Tests (require Postgres)
func TestSocial_InsertFriendRequest_Success(t *testing.T) {
	repo, _, _ := newTestInfra(t)
	ctx := context.Background()

	userA := insertTestUser(t, repo)
	userB := insertTestUser(t, repo)

	if err := repo.InsertFriendRequest(ctx, userA, userB); err != nil {
		t.Fatalf("InsertFriendRequest failed: %v", err)
	}
}

func TestSocial_InsertFriendRequest_Idempotent(t *testing.T) {
	repo, _, _ := newTestInfra(t)
	ctx := context.Background()

	userA := insertTestUser(t, repo)
	userB := insertTestUser(t, repo)

	if err := repo.InsertFriendRequest(ctx, userA, userB); err != nil {
		t.Fatalf("first InsertFriendRequest failed: %v", err)
	}
	// ON CONFLICT DO NOTHING — must not error
	if err := repo.InsertFriendRequest(ctx, userA, userB); err != nil {
		t.Fatalf("duplicate InsertFriendRequest failed: %v", err)
	}
}

func TestSocial_AcceptFriendRequest_AppearsInGetFriendIDs(t *testing.T) {
	repo, _, _ := newTestInfra(t)
	ctx := context.Background()

	userA := insertTestUser(t, repo)
	userB := insertTestUser(t, repo)

	if err := repo.InsertFriendRequest(ctx, userA, userB); err != nil {
		t.Fatalf("InsertFriendRequest failed: %v", err)
	}
	if err := repo.AcceptFriendRequest(ctx, userA, userB); err != nil {
		t.Fatalf("AcceptFriendRequest failed: %v", err)
	}

	// Both users should see each other as friends
	friendsOfA, err := repo.GetFriendIDs(ctx, userA)
	if err != nil {
		t.Fatalf("GetFriendIDs for A failed: %v", err)
	}
	if !contains(friendsOfA, userB) {
		t.Errorf("expected userB in A's friend list, got %v", friendsOfA)
	}

	friendsOfB, err := repo.GetFriendIDs(ctx, userB)
	if err != nil {
		t.Fatalf("GetFriendIDs for B failed: %v", err)
	}
	if !contains(friendsOfB, userA) {
		t.Errorf("expected userA in B's friend list, got %v", friendsOfB)
	}
}

func TestSocial_DeclineFriendRequest_RemovedFromFriends(t *testing.T) {
	repo, _, _ := newTestInfra(t)
	ctx := context.Background()

	userA := insertTestUser(t, repo)
	userB := insertTestUser(t, repo)

	if err := repo.InsertFriendRequest(ctx, userA, userB); err != nil {
		t.Fatalf("InsertFriendRequest failed: %v", err)
	}
	if err := repo.DeclineFriendRequest(ctx, userA, userB); err != nil {
		t.Fatalf("DeclineFriendRequest failed: %v", err)
	}

	friends, err := repo.GetFriendIDs(ctx, userA)
	if err != nil {
		t.Fatalf("GetFriendIDs failed: %v", err)
	}
	if contains(friends, userB) {
		t.Error("expected userB to not be in friend list after decline")
	}
}

func TestSocial_GetFriendIDs_NoFriends_ReturnsEmpty(t *testing.T) {
	repo, _, _ := newTestInfra(t)
	ctx := context.Background()

	userA := insertTestUser(t, repo)

	friends, err := repo.GetFriendIDs(ctx, userA)
	if err != nil {
		t.Fatalf("GetFriendIDs failed: %v", err)
	}
	if len(friends) != 0 {
		t.Errorf("expected empty friend list, got %v", friends)
	}
}

// Party Repository Tests (require Postgres)
func TestParty_CreateParty_Success(t *testing.T) {
	repo, _, _ := newTestInfra(t)
	ctx := context.Background()

	leader := insertTestUser(t, repo)

	partyID, err := repo.CreateParty(ctx, leader, 4)
	if err != nil {
		t.Fatalf("CreateParty failed: %v", err)
	}
	if partyID == "" {
		t.Error("expected non-empty party ID")
	}
}

func TestParty_AddAndGetMembers(t *testing.T) {
	repo, _, _ := newTestInfra(t)
	ctx := context.Background()

	leader := insertTestUser(t, repo)
	member := insertTestUser(t, repo)

	partyID, err := repo.CreateParty(ctx, leader, 4)
	if err != nil {
		t.Fatalf("CreateParty failed: %v", err)
	}

	if err := repo.AddPartyMember(ctx, partyID, leader); err != nil {
		t.Fatalf("AddPartyMember (leader) failed: %v", err)
	}
	if err := repo.AddPartyMember(ctx, partyID, member); err != nil {
		t.Fatalf("AddPartyMember (member) failed: %v", err)
	}

	members, err := repo.GetPartyMembers(ctx, partyID)
	if err != nil {
		t.Fatalf("GetPartyMembers failed: %v", err)
	}
	if len(members) != 2 {
		t.Errorf("expected 2 members, got %d", len(members))
	}
}

func TestParty_AddPartyMember_Idempotent(t *testing.T) {
	repo, _, _ := newTestInfra(t)
	ctx := context.Background()

	leader := insertTestUser(t, repo)
	partyID, _ := repo.CreateParty(ctx, leader, 4)

	if err := repo.AddPartyMember(ctx, partyID, leader); err != nil {
		t.Fatalf("first AddPartyMember failed: %v", err)
	}
	// ON CONFLICT DO NOTHING — must not error
	if err := repo.AddPartyMember(ctx, partyID, leader); err != nil {
		t.Fatalf("duplicate AddPartyMember failed: %v", err)
	}
}

func TestParty_RemovePartyMember_Success(t *testing.T) {
	repo, _, _ := newTestInfra(t)
	ctx := context.Background()

	leader := insertTestUser(t, repo)
	member := insertTestUser(t, repo)

	partyID, _ := repo.CreateParty(ctx, leader, 4)
	repo.AddPartyMember(ctx, partyID, leader)
	repo.AddPartyMember(ctx, partyID, member)

	if err := repo.RemovePartyMember(ctx, partyID, member); err != nil {
		t.Fatalf("RemovePartyMember failed: %v", err)
	}

	members, err := repo.GetPartyMembers(ctx, partyID)
	if err != nil {
		t.Fatalf("GetPartyMembers failed: %v", err)
	}
	if contains(members, member) {
		t.Error("expected removed member to not be in member list")
	}
}

func TestParty_GetPartyLeader_ReturnsCorrectLeader(t *testing.T) {
	repo, _, _ := newTestInfra(t)
	ctx := context.Background()

	leader := insertTestUser(t, repo)
	partyID, _ := repo.CreateParty(ctx, leader, 4)

	gotLeader, err := repo.GetPartyLeader(ctx, partyID)
	if err != nil {
		t.Fatalf("GetPartyLeader failed: %v", err)
	}
	if gotLeader != leader {
		t.Errorf("expected leader %s, got %s", leader, gotLeader)
	}
}

func TestParty_UpdatePartyLeader_TransfersLeadership(t *testing.T) {
	repo, _, _ := newTestInfra(t)
	ctx := context.Background()

	leader := insertTestUser(t, repo)
	newLeader := insertTestUser(t, repo)

	partyID, _ := repo.CreateParty(ctx, leader, 4)
	repo.AddPartyMember(ctx, partyID, newLeader)

	if err := repo.UpdatePartyLeader(ctx, partyID, newLeader); err != nil {
		t.Fatalf("UpdatePartyLeader failed: %v", err)
	}

	gotLeader, err := repo.GetPartyLeader(ctx, partyID)
	if err != nil {
		t.Fatalf("GetPartyLeader failed: %v", err)
	}
	if gotLeader != newLeader {
		t.Errorf("expected new leader %s, got %s", newLeader, gotLeader)
	}
}

func TestParty_DisbandParty_RemovesPartyAndMembers(t *testing.T) {
	repo, _, _ := newTestInfra(t)
	ctx := context.Background()

	leader := insertTestUser(t, repo)
	member := insertTestUser(t, repo)

	partyID, _ := repo.CreateParty(ctx, leader, 4)
	repo.AddPartyMember(ctx, partyID, leader)
	repo.AddPartyMember(ctx, partyID, member)

	if err := repo.DisbandParty(ctx, partyID); err != nil {
		t.Fatalf("DisbandParty failed: %v", err)
	}

	// After disband, members list should be empty (FK cascade)
	members, err := repo.GetPartyMembers(ctx, partyID)
	if err != nil {
		t.Fatalf("GetPartyMembers after disband failed: %v", err)
	}
	if len(members) != 0 {
		t.Errorf("expected empty member list after disband, got %v", members)
	}
}

func TestParty_GetUserCurrentParty_ReturnsPartyID(t *testing.T) {
	repo, _, _ := newTestInfra(t)
	ctx := context.Background()

	leader := insertTestUser(t, repo)
	partyID, _ := repo.CreateParty(ctx, leader, 4)
	repo.AddPartyMember(ctx, partyID, leader)

	gotPartyID, err := repo.GetUserCurrentParty(ctx, leader)
	if err != nil {
		t.Fatalf("GetUserCurrentParty failed: %v", err)
	}
	if gotPartyID != partyID {
		t.Errorf("expected partyID %s, got %s", partyID, gotPartyID)
	}
}

func TestParty_GetUserCurrentParty_NotInParty_ReturnsEmpty(t *testing.T) {
	repo, _, _ := newTestInfra(t)
	ctx := context.Background()

	user := insertTestUser(t, repo)

	partyID, err := repo.GetUserCurrentParty(ctx, user)
	if err != nil {
		t.Fatalf("GetUserCurrentParty failed: %v", err)
	}
	if partyID != "" {
		t.Errorf("expected empty partyID for user not in any party, got %s", partyID)
	}
}

func TestSocial_HandlePartyChat_DeliversToMembers(t *testing.T) {
	repo, wsStore, cfg := newTestInfra(t)
	ctx := context.Background()

	hub := NewHub(cfg.WSJSONMode)
	pubsub := NewPubSubService(wsStore, hub)
	presence := NewPresenceStore(wsStore, cfg.WSPresenceTTL)
	handler := NewSocialHandler(hub, pubsub, presence, repo, wsStore, nil, nil)

	leader := insertTestUser(t, repo)
	member := insertTestUser(t, repo)
	partyID, _ := repo.CreateParty(ctx, leader, 4)
	repo.AddPartyMember(ctx, partyID, leader)
	repo.AddPartyMember(ctx, partyID, member)

	leaderClient := newFakeClient(leader, hub, cfg)
	memberClient := newFakeClient(member, hub, cfg)
	hub.Register(ctx, leaderClient)
	hub.Register(ctx, memberClient)

	payload, _ := json.Marshal(PartyChatPayload{Message: "hello squad"})
	handler.HandlePartyChat(ctx, leaderClient, payload)

	data := drainSend(memberClient, 100*time.Millisecond)
	if data == nil {
		t.Fatal("expected party chat message delivered to member")
	}
}

func TestSocial_HandleDirectChat_DeliversToTarget(t *testing.T) {
	repo, wsStore, cfg := newTestInfra(t)
	ctx := context.Background()

	hub := NewHub(cfg.WSJSONMode)
	pubsub := NewPubSubService(wsStore, hub)
	presence := NewPresenceStore(wsStore, cfg.WSPresenceTTL)
	handler := NewSocialHandler(hub, pubsub, presence, repo, wsStore, nil, nil)

	sender := insertTestUser(t, repo)
	target := insertTestUser(t, repo)

	senderClient := newFakeClient(sender, hub, cfg)
	targetClient := newFakeClient(target, hub, cfg)
	hub.Register(ctx, senderClient)
	hub.Register(ctx, targetClient)

	if err := repo.InsertFriendRequest(ctx, sender, target); err != nil {
		t.Fatalf("InsertFriendRequest failed: %v", err)
	}

	if err := repo.AcceptFriendRequest(ctx, sender, target); err != nil {
		t.Fatalf("AcceptFriendRequest failed: %v", err)
	}

	payload, _ := json.Marshal(DirectChatPayload{TargetUserID: target, Message: "hey"})
	handler.HandleDirectChat(ctx, senderClient, payload)

	data := drainSend(targetClient, 100*time.Millisecond)
	if data == nil {
		t.Fatal("expected direct chat message delivered to target")
	}
}

func TestSocial_HandleMatchAccept_IncrementsCounter(t *testing.T) {
	repo, wsStore, cfg := newTestInfra(t)
	ctx := context.Background()

	hub := NewHub(cfg.WSJSONMode)
	pubsub := NewPubSubService(wsStore, hub)
	presence := NewPresenceStore(wsStore, cfg.WSPresenceTTL)
	handler := NewSocialHandler(hub, pubsub, presence, repo, wsStore, nil, nil)

	userID := uuid.New().String()
	client := newFakeClient(userID, hub, cfg)
	matchToken := "test_token_999"

	payload, _ := json.Marshal(MatchAcceptPayload{MatchToken: matchToken})
	handler.HandleMatchAccept(ctx, client, payload)

	readyKey := fmt.Sprintf("%s:%s", KeyReadyCheck(matchToken), userID)
	val, err := wsStore.Get(ctx, readyKey)
	if err != nil {
		t.Fatalf("expected ready key to exist: %v", err)
	}
	if val != "1" {
		t.Errorf("expected counter 1, got %s", val)
	}
}

// Helper
func contains(slice []string, val string) bool {
	for _, s := range slice {
		if s == val {
			return true
		}
	}
	return false
}
