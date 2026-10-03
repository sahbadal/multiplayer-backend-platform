package matchmaker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"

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

type matchedEntry struct {
	Entry  QueueEntry
	Member string
	Score  float64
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

	return m.store.ZRem(ctx, KeyMatchQueue(mode, region), member)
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
	entries, err := m.store.ZRangeWithScores(ctx, KeyMatchQueue(mode, region))
	if err != nil || len(entries) == 0 {
		return
	}

	baseScore := entries[0].Score
	matchedEntries := make([]matchedEntry, 0, m.cfg.PlayersPerMatch)
	matchedUserIDs := make([]string, 0, m.cfg.PlayersPerMatch)
	matchedMembers := make([]string, 0, m.cfg.PlayersPerMatch)

	for _, zentry := range entries {
		queueEntry, err := ParseQueueEntry(zentry.Member)
		if err != nil {
			slog.WarnContext(ctx, "invalid queue entry skipped",
				"member", zentry.Member,
				"err", err,
			)
			continue
		}

		if math.Abs(zentry.Score-baseScore) > float64(m.cfg.MaxSkillDiff) {
			continue
		}

		if len(matchedUserIDs)+len(queueEntry.PlayerIDs) > m.cfg.PlayersPerMatch {
			continue
		}

		matchedEntries = append(matchedEntries, matchedEntry{
			Entry:  queueEntry,
			Member: zentry.Member,
			Score:  zentry.Score,
		})
		matchedUserIDs = append(matchedUserIDs, queueEntry.PlayerIDs...)
		matchedMembers = append(matchedMembers, zentry.Member)

		if len(matchedUserIDs) == m.cfg.PlayersPerMatch {
			break
		}
	}

	if len(matchedUserIDs) < m.cfg.PlayersPerMatch || len(matchedEntries) < 2 {
		return
	}

	if err := m.store.ZRem(ctx, KeyMatchQueue(mode, region), matchedMembers...); err != nil {
		slog.ErrorContext(ctx, "failed to remove matched queue entries", "err", err)
		return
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

		for _, entry := range matchedEntries {
			if rqErr := m.store.ZAdd(ctx, KeyMatchQueue(mode, region), entry.Score, entry.Member); rqErr != nil {
				slog.WarnContext(ctx, "requeue after provision failure failed", "member", entry.Member, "err", rqErr)
			}
		}
		return
	}

	joinTickets, err := issueJoinTickets(m.tickets, matchID, matchedUserIDs, m.cfg.JoinTicketTTL)
	if err != nil {
		slog.ErrorContext(ctx, "failed to issue join tickets", "matchID", matchID, "err", err)

		if cleanupErr := m.provisioner.Deprovision(ctx, handle.ServerID); cleanupErr != nil {
			slog.ErrorContext(ctx, "failed to cleanup server after ticket failure",
				"matchID", matchID, "serverID", handle.ServerID, "err", cleanupErr)
		}

		m.requeueMatchedEntries(ctx, mode, region, matchedEntries)
		return
	}

	activeServer, err := NewActiveGameServer(
		matchID,
		mode,
		region,
		matchedUserIDs,
		handle,
	)
	if err != nil {
		slog.ErrorContext(
			ctx,
			"failed to build active game server record",
			"matchID", matchID,
			"serverID", handle.ServerID,
			"err", err,
		)

		if cleanupErr := m.provisioner.Deprovision(ctx, handle.ServerID); cleanupErr != nil {
			slog.ErrorContext(
				ctx,
				"failed to cleanup server after record creation failure",
				"matchID", matchID,
				"serverID", handle.ServerID,
				"err", cleanupErr,
			)
		}

		m.requeueMatchedEntries(ctx, mode, region, matchedEntries)
		return
	}

	serverData, err := activeServer.Marshal()
	if err != nil {
		slog.ErrorContext(
			ctx,
			"failed to marshal active game server",
			"matchID", matchID,
			"err", err,
		)

		if cleanupErr := m.provisioner.Deprovision(ctx, handle.ServerID); cleanupErr != nil {
			slog.ErrorContext(
				ctx,
				"failed to cleanup server after marshal failure",
				"matchID", matchID,
				"serverID", handle.ServerID,
				"err", cleanupErr,
			)
		}

		m.requeueMatchedEntries(ctx, mode, region, matchedEntries)
		return
	}

	if err := m.store.Set(
		ctx,
		KeyActiveServer(matchID),
		string(serverData),
		m.cfg.ActiveGameServerTTL,
	); err != nil {
		slog.ErrorContext(
			ctx,
			"failed to save active game server",
			"matchID", matchID,
			"serverID", handle.ServerID,
			"err", err,
		)

		if cleanupErr := m.provisioner.Deprovision(ctx, handle.ServerID); cleanupErr != nil {
			slog.ErrorContext(
				ctx,
				"failed to cleanup untracked server",
				"matchID", matchID,
				"serverID", handle.ServerID,
				"err", cleanupErr,
			)
		}

		m.requeueMatchedEntries(ctx, mode, region, matchedEntries)
		return
	}

	m.publishMatchFound(ctx, matchedUserIDs, joinTickets, MatchFoundEvent{
		MatchID:    matchID,
		ServerAddr: fmt.Sprintf("%s:%d", handle.IP, handle.Port),
		Players:    matchedUserIDs,
		Mode:       mode,
		Region:     region,
	})
}

func (m *MatchmakingService) publishMatchFound(ctx context.Context, playerIDs []string, joinTickets map[string]string, event MatchFoundEvent) {
	envelope := matchAnnouncement{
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

func (m *MatchmakingService) isInQueue(ctx context.Context, userID, mode, region string) (bool, error) {
	return m.store.ZExists(ctx, KeyMatchQueue(mode, region), userID)
}

func (m *MatchmakingService) requeueMatchedEntries(
	ctx context.Context,
	mode string,
	region string,
	entries []matchedEntry,
) {
	for _, entry := range entries {
		if err := m.store.ZAdd(
			ctx,
			KeyMatchQueue(mode, region),
			entry.Score,
			entry.Member,
		); err != nil {
			slog.ErrorContext(
				ctx,
				"failed to requeue matched entry",
				"member", entry.Member,
				"mode", mode,
				"region", region,
				"err", err,
			)
		}
	}
}

func (m *MatchmakingService) GetActiveGameServer(
	ctx context.Context,
	matchID string,
) (*ActiveGameServer, error) {
	if matchID == "" {
		return nil, errors.New("match id is required")
	}

	serverData, err := m.store.Get(
		ctx,
		KeyActiveServer(matchID),
	)
	if err != nil {
		return nil, fmt.Errorf(
			"%w: matchID=%s",
			ErrActiveGameServerNotFound,
			matchID,
		)
	}

	activeServer, err := ParseActiveGameServer(serverData)
	if err != nil {
		return nil, fmt.Errorf(
			"parse active game server: %w",
			err,
		)
	}

	return activeServer, nil
}

func (m *MatchmakingService) RemoveActiveGameServer(
	ctx context.Context,
	matchID string,
) error {
	activeServer, err := m.GetActiveGameServer(ctx, matchID)
	if err != nil {
		return err
	}

	if err := m.provisioner.Deprovision(
		ctx,
		activeServer.ServerID,
	); err != nil {
		return fmt.Errorf(
			"deprovision active game server: %w",
			err,
		)
	}

	if err := m.store.Delete(
		ctx,
		KeyActiveServer(matchID),
	); err != nil {
		return fmt.Errorf(
			"delete active game server: %w",
			err,
		)
	}

	slog.InfoContext(
		ctx,
		"active game server removed",
		"matchID", matchID,
		"serverID", activeServer.ServerID,
	)

	return nil
}
