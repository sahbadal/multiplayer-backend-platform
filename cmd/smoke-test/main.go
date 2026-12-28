package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	config "github.com/sahbadal/multiplayer-backend-platform/config"
	"github.com/sahbadal/multiplayer-backend-platform/internal/matchmaker"
	pb "github.com/sahbadal/multiplayer-backend-platform/pb/matchmaker"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/database"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/middleware"
	"github.com/valkey-io/valkey-go"
)

const devNonce = "mock_development_nonce"

type wsMessage struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

type matchFound struct {
	MatchID    string   `json:"matchId"`
	ServerAddr string   `json:"serverAddr"`
	JoinTicket string   `json:"joinTicket"`
	Players    []string `json:"players"`
	Mode       string   `json:"mode"`
	Region     string   `json:"region"`
}

type player struct {
	name     string
	token    string
	conn     *websocket.Conn
	incoming chan wsMessage
}

func main() {
	userA := flag.String("userA", "smoke_alice", "meta user id for player A")
	userB := flag.String("userB", "smoke_bob", "meta user id for player B")
	mode := flag.String("mode", "casual", "game mode to queue for")
	region := flag.String("region", "local", "region to queue in")
	timeout := flag.Duration("timeout", 60*time.Second, "overall timeout")
	gameServer := flag.Bool("game-server", false, "let the local dummy game server end the match (LOCAL_GAME_SERVER_BIN set)")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		fail("config load", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	identityURL := "http://localhost:" + cfg.Port
	socialHTTP := "http://localhost:" + cfg.PortSocial
	socialWS := "ws://localhost:" + cfg.PortSocial + "/ws"
	matchmakerAddr := "localhost:" + cfg.PortMatchmaker

	// 1. Health checks
	step(1, "health checks")
	mustHealthy(ctx, "identity", identityURL+"/health")
	mustHealthy(ctx, "social", socialHTTP+"/health")

	// 2. Login both players
	step(2, "login players (meta dev mode)")
	a := &player{name: *userA, token: mustLogin(ctx, identityURL, *userA)}
	b := &player{name: *userB, token: mustLogin(ctx, identityURL, *userB)}
	ok("both players logged in")

	// 3. WebSocket connect
	step(3, "websocket connect")
	for _, p := range []*player{a, b} {
		mustConnect(ctx, socialWS, p)
		defer p.conn.Close(websocket.StatusNormalClosure, "smoke test done")
	}
	ok("both players connected")

	// 4. Queue join
	step(4, fmt.Sprintf("queue join (mode=%s region=%s)", *mode, *region))
	for _, p := range []*player{a, b} {
		mustSend(ctx, p, "match.queue_join", map[string]string{"mode": *mode, "region": *region})
	}
	ok("queue_join sent for both")

	// 5. Wait for match.found
	step(5, "waiting for match.found (match loop runs every MATCH_CHECK_INTERVAL)")
	foundA := mustWaitMatchFound(ctx, a)
	foundB := mustWaitMatchFound(ctx, b)
	if foundA.MatchID != foundB.MatchID {
		fail("match.found", fmt.Errorf("players got different match ids: %s vs %s", foundA.MatchID, foundB.MatchID))
	}
	ok(fmt.Sprintf("matchId=%s server=%s players=%d", foundA.MatchID, foundA.ServerAddr, len(foundA.Players)))
	ok("no s2sToken in client payloads")

	// 5b. Join tickets — verified the way a game server would
	step(5, "join tickets")
	s2s, err := middleware.NewS2STokenService(cfg.S2SPasetoKey, cfg.S2STokenTTL)
	if err != nil {
		fail("s2s service", err)
	}
	userIDA := mustVerifyTicket(s2s, a.name, foundA)
	userIDB := mustVerifyTicket(s2s, b.name, foundB)
	if userIDA == userIDB {
		fail("join tickets", errors.New("both players got a ticket for the same user"))
	}
	ok("each player has their own valid ticket for this match")

	// 6. Active server stored in Valkey
	step(6, "active server record in valkey")
	vk, err := database.NewValkey(ctx, cfg)
	if err != nil {
		fail("valkey connect", err)
	}
	defer vk.Close()

	serverKey := matchmaker.KeyActiveServer(foundA.MatchID)
	if n := mustExists(ctx, vk, serverKey); n != 1 {
		fail("valkey", fmt.Errorf("expected key %s to exist", serverKey))
	}
	ok("key exists: " + serverKey)

	// 6b. Game server checks each player's ticket with the matchmaker
	step(6, "game server verifies join tickets")
	mustVerifyTicketsRPC(ctx, matchmakerAddr, s2s, foundA, foundB)

	if *gameServer {
		step(7, "game server plays the match and calls EndMatch itself")
		ok("skipping manual EndMatch checks")
	} else {

		// 7. EndMatch checks
		step(7, "EndMatch (s2s auth)")
		conn, err := grpc.NewClient(matchmakerAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			fail("grpc dial", err)
		}
		defer conn.Close()
		client := pb.NewMatchmakerServiceClient(conn)

		// 7a. no token → Unauthenticated
		_, err = client.EndMatch(ctx, &pb.EndMatchRequest{MatchId: foundA.MatchID})
		expectCode("EndMatch without token", err, codes.Unauthenticated)

		// 7b. a player's join ticket must NOT work as a game-server token
		ticketCtx := metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+foundA.JoinTicket)
		_, err = client.EndMatch(ticketCtx, &pb.EndMatchRequest{MatchId: foundA.MatchID})
		expectCode("EndMatch with player join ticket", err, codes.Unauthenticated)

		// From here on we act as the game server: in production the server receives
		// its S2S token via the S2S_TOKEN env var from the provisioner. Here we mint
		// one with the same key, because clients no longer receive it.
		s2sToken, err := s2s.Issue(foundA.MatchID)
		if err != nil {
			fail("mint s2s token", err)
		}
		authCtx := metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+s2sToken)

		// 7c. valid token, different match id → PermissionDenied
		_, err = client.EndMatch(authCtx, &pb.EndMatchRequest{MatchId: "00000000-0000-0000-0000-000000000000"})
		expectCode("EndMatch with mismatched match_id", err, codes.PermissionDenied)

		// 7d. happy path
		resp, err := client.EndMatch(authCtx, &pb.EndMatchRequest{MatchId: foundA.MatchID})
		if err != nil || !resp.Removed {
			fail("EndMatch", fmt.Errorf("expected removed=true, got resp=%v err=%v", resp, err))
		}
		ok("EndMatch removed=true")

		if n := mustExists(ctx, vk, serverKey); n != 0 {
			fail("valkey", fmt.Errorf("expected key %s to be deleted", serverKey))
		}
		ok("active server key deleted")

		// 7e. idempotent second call
		resp, err = client.EndMatch(authCtx, &pb.EndMatchRequest{MatchId: foundA.MatchID})
		if err != nil || !resp.Removed {
			fail("EndMatch (repeat)", fmt.Errorf("expected idempotent removed=true, got resp=%v err=%v", resp, err))
		}
		ok("second EndMatch is idempotent")

	}

	// 8. Post-match state reset
	step(8, "match.ended → players back online")
	for _, p := range []*player{a, b} {
		mustWaitMatchEnded(ctx, p, foundA.MatchID)
	}

	if *gameServer {
		if n := mustExists(ctx, vk, serverKey); n != 0 {
			fail("valkey", fmt.Errorf("expected key %s to be deleted by EndMatch", serverKey))
		}
		ok("game server ended the match and its record is gone")
	}

	fmt.Println("\n✅ SMOKE TEST PASSED")
}

// ---------- helpers ----------

func step(n int, title string) {
	fmt.Printf("\n[%d] %s\n", n, title)
}

func ok(msg string) {
	fmt.Println("    ✔", msg)
}

func fail(stage string, err error) {
	fmt.Printf("    ✘ %s: %v\n\n❌ SMOKE TEST FAILED\n", stage, err)
	os.Exit(1)
}

func expectCode(label string, err error, want codes.Code) {
	if got := status.Code(err); got != want {
		fail(label, fmt.Errorf("expected %v, got %v (err=%v)", want, got, err))
	}
	ok(fmt.Sprintf("%s → %v", label, want))
}

func mustHealthy(ctx context.Context, name, url string) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fail(name+" health", fmt.Errorf("%w (is the %s server running?)", err, name))
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fail(name+" health", fmt.Errorf("status %d", resp.StatusCode))
	}
	ok(name + " is up")
}

func mustLogin(ctx context.Context, identityURL, metaUserID string) string {
	body := fmt.Sprintf(`{"user_id":%q,"nonce":%q}`, metaUserID, devNonce)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost,
		identityURL+"/api/v1/auth/oauth/meta/quest", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fail("login "+metaUserID, err)
	}
	defer resp.Body.Close()

	var out struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Error   string `json:"error"`
		Data    struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		fail("login "+metaUserID, fmt.Errorf("decode response: %w", err))
	}
	if resp.StatusCode != http.StatusOK || out.Data.AccessToken == "" {
		fail("login "+metaUserID, fmt.Errorf("status=%d message=%q error=%q (is DEV_MODE=true?)",
			resp.StatusCode, out.Message, out.Error))
	}
	return out.Data.AccessToken
}

func mustConnect(ctx context.Context, url string, p *player) {
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": []string{"Bearer " + p.token}},
	})
	if err != nil {
		fail("ws connect "+p.name, err)
	}
	p.conn = conn
	p.incoming = make(chan wsMessage, 64)

	// reader goroutine: keeps the connection alive (handles pings) and forwards messages
	go func() {
		defer close(p.incoming)
		for {
			_, data, err := conn.Read(context.Background())
			if err != nil {
				return
			}
			var msg wsMessage
			if json.Unmarshal(data, &msg) == nil {
				p.incoming <- msg
			}
		}
	}()
}

func mustSend(ctx context.Context, p *player, msgType string, payload any) {
	raw, _ := json.Marshal(payload)
	data, _ := json.Marshal(wsMessage{Type: msgType, Payload: raw})
	if err := p.conn.Write(ctx, websocket.MessageText, data); err != nil {
		fail("ws send "+msgType+" for "+p.name, err)
	}
}

func mustWaitMatchFound(ctx context.Context, p *player) matchFound {
	for {
		select {
		case <-ctx.Done():
			fail("match.found for "+p.name, errors.New("timed out — check matchmaker logs (region/mode loop running?)"))
		case msg, open := <-p.incoming:
			if !open {
				fail("match.found for "+p.name, errors.New("websocket closed by server"))
			}
			switch msg.Type {
			case "match.found":
				if bytes.Contains(msg.Payload, []byte("s2sToken")) {
					fail("security", fmt.Errorf("%s received an s2sToken in match.found: %s", p.name, msg.Payload))
				}
				var mf matchFound
				if err := json.Unmarshal(msg.Payload, &mf); err != nil {
					fail("match.found decode", err)
				}
				return mf
			case "error":
				fail("server error for "+p.name, errors.New(string(msg.Payload)))
			default:
				fmt.Printf("    · %s received %s\n", p.name, msg.Type)
			}
		}
	}
}

func mustExists(ctx context.Context, vk valkey.Client, key string) int64 {
	n, err := vk.Do(ctx, vk.B().Exists().Key(key).Build()).AsInt64()
	if err != nil {
		fail("valkey exists "+key, err)
	}
	return n
}

// mustVerifyTicket checks the player's join ticket and returns the user ID inside it.
func mustVerifyTicket(s2s *middleware.S2STokenService, name string, mf matchFound) string {
	if mf.JoinTicket == "" {
		fail("join ticket for "+name, errors.New("joinTicket missing in match.found"))
	}

	matchID, userID, err := s2s.VerifyJoinTicket(mf.JoinTicket)
	if err != nil {
		fail("join ticket for "+name, err)
	}
	if matchID != mf.MatchID {
		fail("join ticket for "+name, fmt.Errorf("ticket match_id %s != event matchId %s", matchID, mf.MatchID))
	}

	inMatch := false
	for _, p := range mf.Players {
		if p == userID {
			inMatch = true
			break
		}
	}
	if !inMatch {
		fail("join ticket for "+name, fmt.Errorf("ticket user %s is not in match players", userID))
	}

	ok(fmt.Sprintf("%s ticket valid (user=%s)", name, userID))
	return userID
}

// mustWaitMatchEnded waits for match.ended and checks that the player's
// presence went back to "online" before it.
func mustWaitMatchEnded(ctx context.Context, p *player, matchID string) {
	backOnline := false
	for {
		select {
		case <-ctx.Done():
			fail("match.ended for "+p.name, errors.New("timed out — is the matchmaker publishing match.ended?"))
		case msg, open := <-p.incoming:
			if !open {
				fail("match.ended for "+p.name, errors.New("websocket closed by server"))
			}
			switch msg.Type {
			case "presence.status.updated":
				var ev struct {
					Status string `json:"status"`
				}
				if json.Unmarshal(msg.Payload, &ev) == nil && ev.Status == "online" {
					backOnline = true
				}
			case "match.ended":
				var ev struct {
					MatchID string `json:"matchId"`
				}
				if err := json.Unmarshal(msg.Payload, &ev); err != nil {
					fail("match.ended decode", err)
				}
				if ev.MatchID != matchID {
					fail("match.ended for "+p.name, fmt.Errorf("wrong matchId %s, want %s", ev.MatchID, matchID))
				}
				if !backOnline {
					fail("presence for "+p.name, errors.New("match.ended arrived but presence never went back to online"))
				}
				ok(p.name + " is online again and received match.ended")
				return
			case "error":
				fail("server error for "+p.name, errors.New(string(msg.Payload)))
			default:
				fmt.Printf("    · %s received %s\n", p.name, msg.Type)
			}
		}
	}
}

// mustVerifyTicketsRPC acts as the game server: it checks both players'
// join tickets with the matchmaker, and checks the RPC rejects bad cases.
func mustVerifyTicketsRPC(ctx context.Context, addr string, s2s *middleware.S2STokenService, a, b matchFound) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		fail("grpc dial", err)
	}
	defer conn.Close()
	client := pb.NewMatchmakerServiceClient(conn)

	token, err := s2s.Issue(a.MatchID)
	if err != nil {
		fail("mint s2s token", err)
	}
	authCtx := metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)

	for _, mf := range []matchFound{a, b} {
		resp, err := client.VerifyJoinTicket(authCtx, &pb.VerifyJoinTicketRequest{JoinTicket: mf.JoinTicket})
		if err != nil || resp.MatchId != a.MatchID || resp.UserId == "" {
			fail("VerifyJoinTicket", fmt.Errorf("resp=%v err=%v", resp, err))
		}
	}
	ok("both tickets accepted by the game server")

	otherToken, _ := s2s.Issue("00000000-0000-0000-0000-000000000000")
	otherCtx := metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+otherToken)
	_, err = client.VerifyJoinTicket(otherCtx, &pb.VerifyJoinTicketRequest{JoinTicket: a.JoinTicket})
	expectCode("ticket checked by another match's server", err, codes.PermissionDenied)

	_, err = client.VerifyJoinTicket(authCtx, &pb.VerifyJoinTicketRequest{JoinTicket: "not-a-ticket"})
	expectCode("garbage ticket", err, codes.Unauthenticated)
}
