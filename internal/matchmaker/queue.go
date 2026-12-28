package matchmaker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/valkey-io/valkey-go"

	config "github.com/sahbadal/multiplayer-backend-platform/config"
)

type MatchFoundEvent struct {
	MatchID    string   `json:"matchId"`
	ServerAddr string   `json:"serverAddr"`
	JoinTicket string   `json:"joinTicket,omitempty"`
	Players    []string `json:"players"`
	Mode       string   `json:"mode"`
	Region     string   `json:"region"`
}

type matchAnnouncement struct {
	Type          string            `json:"type"`
	TargetUserIDs []string          `json:"targetUserIds"`
	JoinTickets   map[string]string `json:"joinTickets"`
	Event         MatchFoundEvent   `json:"event"`
}

type MatchmakingService struct {
	store       MatchStore
	cfg         *config.Config
	provisioner GameServerProvisioner
	tickets     JoinTicketIssuer
}

func NewMatchmakingService(store MatchStore, cfg *config.Config, provisioner GameServerProvisioner, tickets JoinTicketIssuer) *MatchmakingService {
	return &MatchmakingService{store: store, cfg: cfg, provisioner: provisioner, tickets: tickets}
}

func (m *MatchmakingService) JoinQueue(ctx context.Context, userID, mode, region string, skillRating float64, partyID string, partyMemberIDs []string) (alreadyQueued bool, queueSize int64, err error) {

	entry := NewSoloQueueEntry(userID)
	if partyID != "" && len(partyMemberIDs) > 0 {
		entry = NewPartyQueueEntry(userID, partyID, partyMemberIDs)
	}

	member, err := entry.MarshalMember()
	if err != nil {
		return false, 0, err
	}

	inQueue, err := m.isInQueue(ctx, member, mode, region)
	if err != nil {
		return false, 0, err
	}
	if inQueue {
		size, _ := m.store.ZCard(ctx, KeyMatchQueue(mode, region))
		return true, size, nil
	}

	if err := m.store.ZAdd(ctx, KeyMatchQueue(mode, region), skillRating, member); err != nil {
		return false, 0, err
	}

	// remember when the entry joined, so its skill window can widen over time
	if err := m.store.ZAdd(ctx, KeyQueueSince(mode, region), nowSeconds(), member); err != nil {
		slog.WarnContext(ctx, "failed to record queue join time", "userID", userID, "err", err)
	}

	size, err := m.store.ZCard(ctx, KeyMatchQueue(mode, region))
	if err != nil {
		size = 0
	}

	slog.InfoContext(ctx, "player joined queue", "userID", userID, "partyID", partyID, "players", len(entry.PlayerIDs), "mode", mode, "region", region, "skill", skillRating, "queueSize", size)
	return false, size, nil
}

// LeaveQueue removes a player from a specific mode's queue.
func (m *MatchmakingService) LeaveQueue(ctx context.Context, userID, mode, region string, partyID string, partyMemberIDs []string) error {
	entry := NewSoloQueueEntry(userID)
	if partyID != "" && len(partyMemberIDs) > 0 {
		entry = NewPartyQueueEntry(userID, partyID, partyMemberIDs)
	}

	member, err := entry.MarshalMember()
	if err != nil {
		return err
	}

	if err := m.store.ZRem(ctx, KeyMatchQueue(mode, region), member); err != nil {
		return err
	}
	m.clearWaitTimes(ctx, mode, region, member)
	return nil
}

// LeaveAllQueues removes the user from every (mode, region) queue.
func (m *MatchmakingService) LeaveAllQueues(ctx context.Context, userID string, modes, regions []string) int {
	left := 0
	for _, mode := range modes {
		for _, region := range regions {
			key := KeyMatchQueue(mode, region)

			entries, err := m.store.ZRangeWithScores(ctx, key)
			if err != nil {
				slog.WarnContext(ctx, "failed to scan queue on disconnect",
					"userID", userID, "mode", mode, "region", region, "err", err)
				continue
			}

			for _, e := range entries {
				qe, err := ParseQueueEntry(e.Member)
				if err != nil {
					continue
				}
				if !slices.Contains(qe.PlayerIDs, userID) {
					continue
				}
				if err := m.store.ZRem(ctx, key, e.Member); err != nil {
					slog.WarnContext(ctx, "failed to remove entry on disconnect",
						"userID", userID, "mode", mode, "region", region, "err", err)
				} else {
					m.clearWaitTimes(ctx, mode, region, e.Member)
					left++
				}
			}
		}
	}
	return left
}

// RunMatchLoop periodically attempts to assemble matches for a given mode.
func (m *MatchmakingService) RunMatchLoop(ctx context.Context, mode, region string) {
	ticker := time.NewTicker(m.cfg.MatchCheckInterval)
	defer ticker.Stop()
	slog.InfoContext(ctx, "matchmaking loop started", "mode", mode, "region", region)

	for {
		select {
		case <-ticker.C:
			m.tryMatch(ctx, mode, region)
		case <-ctx.Done():
			slog.InfoContext(ctx, "matchmaking loop stopped", "mode", mode, "region", region)
			return
		}
	}
}

func (m *MatchmakingService) tryMatch(ctx context.Context, mode, region string) {
	queueKey := KeyMatchQueue(mode, region)

	entries, err := m.store.ZRangeWithScores(ctx, queueKey)
	if err != nil || len(entries) < 2 {
		return
	}

	joinTimes, err := m.store.ZRangeWithScores(ctx, KeyQueueSince(mode, region))
	if err != nil {
		slog.WarnContext(ctx, "failed to load queue join times, treating wait as 0", "err", err)
		joinTimes = nil
	}

	candidates := buildCandidates(ctx, entries, joinTimes, nowSeconds())
	matchedEntries := selectMatch(candidates, m.cfg.PlayersPerMatch, m.skillWindow)
	if matchedEntries == nil {
		return
	}

	// take the entries out of the queue; abort if another instance got one first
	if !m.claimEntries(ctx, queueKey, matchedEntries) {
		return
	}

	matchedUserIDs := make([]string, 0, m.cfg.PlayersPerMatch)
	matchedMembers := make([]string, 0, len(matchedEntries))
	for _, e := range matchedEntries {
		matchedUserIDs = append(matchedUserIDs, e.Entry.PlayerIDs...)
		matchedMembers = append(matchedMembers, e.Member)
	}

	matchID := uuid.New().String()
	slog.InfoContext(ctx, "match found", "matchID", matchID, "players", matchedUserIDs, "entries", len(matchedEntries), "mode", mode, "region", region)

	provisionCtx, cancelProvision := context.WithTimeout(ctx, m.cfg.MatchProvisionTimeout)
	defer cancelProvision()

	handle, err := m.provisioner.Provision(provisionCtx, ProvisionRequest{
		MatchID: matchID,
		Mode:    mode,
		Region:  region,
		Players: matchedUserIDs,
	})
	if err != nil {
		slog.ErrorContext(ctx, "provisioning failed, requeuing entries", "matchID", matchID, "err", err)
		m.requeueMatchedEntries(ctx, mode, region, matchedEntries)
		return
	}

	joinTickets, err := issueJoinTickets(m.tickets, matchID, matchedUserIDs, m.cfg.JoinTicketTTL)
	if err != nil {
		slog.ErrorContext(ctx, "failed to issue join tickets", "matchID", matchID, "err", err)
		m.abandonMatch(ctx, mode, region, matchID, handle.ServerID, matchedEntries)
		return
	}

	activeServer, err := NewActiveGameServer(matchID, mode, region, matchedUserIDs, handle)
	if err != nil {
		slog.ErrorContext(ctx, "failed to build active game server record", "matchID", matchID, "serverID", handle.ServerID, "err", err)
		m.abandonMatch(ctx, mode, region, matchID, handle.ServerID, matchedEntries)
		return
	}

	serverData, err := activeServer.Marshal()
	if err != nil {
		slog.ErrorContext(ctx, "failed to marshal active game server", "matchID", matchID, "err", err)
		m.abandonMatch(ctx, mode, region, matchID, handle.ServerID, matchedEntries)
		return
	}

	if err := m.store.Set(ctx, KeyActiveServer(matchID), string(serverData), m.cfg.ActiveGameServerTTL); err != nil {
		slog.ErrorContext(ctx, "failed to save active game server", "matchID", matchID, "serverID", handle.ServerID, "err", err)
		m.abandonMatch(ctx, mode, region, matchID, handle.ServerID, matchedEntries)
		return
	}

	m.trackActiveMatch(ctx, matchID)

	m.publishMatchFound(ctx, matchedUserIDs, joinTickets, MatchFoundEvent{
		MatchID:    matchID,
		ServerAddr: fmt.Sprintf("%s:%d", handle.IP, handle.Port),
		Players:    matchedUserIDs,
		Mode:       mode,
		Region:     region,
	})

	m.clearWaitTimes(ctx, mode, region, matchedMembers...)
}

// skillWindow is the max MMR gap an anchor accepts after waiting waitSeconds:
// MAX_SKILL_DIFF + MATCH_SKILL_WINDOW_GROWTH per second, capped at
// MATCH_SKILL_WINDOW_MAX (0 = no cap).
func (m *MatchmakingService) skillWindow(waitSeconds float64) float64 {
	window := float64(m.cfg.MaxSkillDiff) + float64(m.cfg.MatchSkillWindowGrowth)*waitSeconds
	if limit := float64(m.cfg.MatchSkillWindowMax); limit > 0 && window > limit {
		return limit
	}
	return window
}

// buildCandidates turns queue members into match candidates with their wait time.
// Entries without a recorded join time count as just joined.
func buildCandidates(ctx context.Context, entries, joinTimes []valkey.ZScore, now float64) []matchedEntry {
	joinedAt := make(map[string]float64, len(joinTimes))
	for _, jt := range joinTimes {
		joinedAt[jt.Member] = jt.Score
	}

	candidates := make([]matchedEntry, 0, len(entries))
	for _, z := range entries {
		qe, err := ParseQueueEntry(z.Member)
		if err != nil {
			slog.WarnContext(ctx, "invalid queue entry skipped", "member", z.Member, "err", err)
			continue
		}

		wait := 0.0
		if t, ok := joinedAt[z.Member]; ok && now > t {
			wait = now - t
		}

		candidates = append(candidates, matchedEntry{
			Entry:       qe,
			Member:      z.Member,
			Score:       z.Score,
			WaitSeconds: wait,
		})
	}
	return candidates
}

// claimEntries removes the picked entries from the queue one at a time.
// ZREM succeeds for exactly one caller per member, so even with several
// matchmaker instances a player can never land in two matches. If an entry is
// already gone (another instance took it, or the player left), the entries we
// did take are put back and this match attempt is dropped.
func (m *MatchmakingService) claimEntries(ctx context.Context, queueKey string, picked []matchedEntry) bool {
	claimed := make([]matchedEntry, 0, len(picked))

	for _, e := range picked {
		removed, err := m.store.ZRemCount(ctx, queueKey, e.Member)
		if err == nil && removed == 1 {
			claimed = append(claimed, e)
			continue
		}

		if err != nil {
			slog.WarnContext(ctx, "failed to claim queue entry", "member", e.Member, "err", err)
		} else {
			slog.InfoContext(ctx, "queue entry already taken, dropping match attempt", "member", e.Member)
		}

		for _, c := range claimed {
			if rqErr := m.store.ZAdd(ctx, queueKey, c.Score, c.Member); rqErr != nil {
				slog.ErrorContext(ctx, "failed to restore claimed entry", "member", c.Member, "err", rqErr)
			}
		}
		return false
	}

	return true
}

// abandonMatch cleans up a provisioned server and puts players back in queue.
func (m *MatchmakingService) abandonMatch(ctx context.Context, mode, region, matchID, serverID string, entries []matchedEntry) {
	if err := m.provisioner.Deprovision(ctx, serverID); err != nil {
		slog.ErrorContext(ctx, "failed to clean up game server for abandoned match",
			"matchID", matchID, "serverID", serverID, "err", err)
	}
	m.requeueMatchedEntries(ctx, mode, region, entries)
}

func (m *MatchmakingService) clearWaitTimes(ctx context.Context, mode, region string, members ...string) {
	if len(members) == 0 {
		return
	}
	if err := m.store.ZRem(ctx, KeyQueueSince(mode, region), members...); err != nil {
		slog.WarnContext(ctx, "failed to clear queue join times", "mode", mode, "region", region, "err", err)
	}
}

func nowSeconds() float64 {
	return float64(time.Now().UnixMilli()) / 1000
}

func (m *MatchmakingService) publishMatchFound(ctx context.Context, playerIDs []string, joinTickets map[string]string, event MatchFoundEvent) {
	envelope := matchAnnouncement{
		Type:          AnnouncementMatchFound,
		TargetUserIDs: playerIDs,
		JoinTickets:   joinTickets,
		Event:         event,
	}
	data, err := json.Marshal(envelope)
	if err != nil {
		slog.ErrorContext(ctx, "failed to marshal match announcement", "err", err)
		return
	}
	if err := m.store.Publish(ctx, ChannelForMatchEvents(), string(data)); err != nil {
		slog.ErrorContext(ctx, "failed to publish match announcement", "err", err)
	}
}

func (m *MatchmakingService) isInQueue(ctx context.Context, member, mode, region string) (bool, error) {
	return m.store.ZExists(ctx, KeyMatchQueue(mode, region), member)
}

// requeueMatchedEntries puts entries back with their original score. Their
// join times were never cleared, so they keep their place in the wait order.
func (m *MatchmakingService) requeueMatchedEntries(ctx context.Context, mode, region string, entries []matchedEntry) {
	for _, entry := range entries {
		if err := m.store.ZAdd(ctx, KeyMatchQueue(mode, region), entry.Score, entry.Member); err != nil {
			slog.ErrorContext(ctx, "failed to requeue matched entry",
				"member", entry.Member, "mode", mode, "region", region, "err", err)
		}
	}
}

func (m *MatchmakingService) GetActiveGameServer(ctx context.Context, matchID string) (*ActiveGameServer, error) {
	if matchID == "" {
		return nil, errors.New("match id is required")
	}

	serverData, err := m.store.Get(ctx, KeyActiveServer(matchID))
	if err != nil {
		return nil, fmt.Errorf("%w: matchID=%s", ErrActiveGameServerNotFound, matchID)
	}

	activeServer, err := ParseActiveGameServer(serverData)
	if err != nil {
		return nil, fmt.Errorf("parse active game server: %w", err)
	}

	return activeServer, nil
}

func (m *MatchmakingService) RemoveActiveGameServer(ctx context.Context, matchID string) error {
	activeServer, err := m.GetActiveGameServer(ctx, matchID)
	if err != nil {
		return err
	}

	if err := m.provisioner.Deprovision(ctx, activeServer.ServerID); err != nil {
		return fmt.Errorf("deprovision active game server: %w", err)
	}

	if err := m.store.Delete(ctx, KeyActiveServer(matchID)); err != nil {
		return fmt.Errorf("delete active game server: %w", err)
	}

	m.untrackActiveMatch(ctx, matchID)
	m.publishMatchEnded(ctx, activeServer)

	slog.InfoContext(ctx, "active game server removed", "matchID", matchID, "serverID", activeServer.ServerID)
	return nil
}
