package matchmaker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/google/uuid"

	config "github.com/sahbadal/multiplayer-backend-platform/config"
)

type MatchFoundEvent struct {
	MatchID    string   `json:"matchId"`
	ServerAddr string   `json:"serverAddr"`
	S2SToken   string   `json:"s2sToken"`
	Players    []string `json:"players"`
	Mode       string   `json:"mode"`
}

type matchAnnouncement struct {
	TargetUserIDs []string        `json:"targetUserIds"`
	Event         MatchFoundEvent `json:"event"`
}

type MatchmakingService struct {
	store       MatchStore
	cfg         *config.Config
	provisioner GameServerProvisioner
}

func NewMatchmakingService(store MatchStore, cfg *config.Config, provisioner GameServerProvisioner) *MatchmakingService {
	return &MatchmakingService{store: store, cfg: cfg, provisioner: provisioner}
}

func (m *MatchmakingService) JoinQueue(ctx context.Context, userID, mode string, skillRating float64) (alreadyQueued bool, queueSize int64, err error) {
	inQueue, err := m.isInQueue(ctx, userID, mode)
	if err != nil {
		return false, 0, err
	}
	if inQueue {
		size, _ := m.store.ZCard(ctx, KeyMatchQueue(mode))
		return true, size, nil
	}

	if err := m.store.ZAdd(ctx, KeyMatchQueue(mode), skillRating, userID); err != nil {
		return false, 0, err
	}

	size, err := m.store.ZCard(ctx, KeyMatchQueue(mode))
	if err != nil {
		size = 0
	}

	slog.InfoContext(ctx, "player joined queue", "userID", userID, "mode", mode, "skill", skillRating, "queueSize", size)
	return false, size, nil
}

// LeaveQueue removes a player from a specific mode's queue.
func (m *MatchmakingService) LeaveQueue(ctx context.Context, userID, mode string) error {
	return m.store.ZRem(ctx, KeyMatchQueue(mode), userID)
}

// LeaveAllQueues removes a player from every known mode's queue.

func (m *MatchmakingService) LeaveAllQueues(ctx context.Context, userID string) int {
	left := 0
	for _, mode := range m.cfg.MatchmakerModes {
		if err := m.store.ZRem(ctx, KeyMatchQueue(mode), userID); err != nil {
			slog.WarnContext(ctx, "failed to remove from queue on disconnect",
				"userID", userID, "mode", mode, "err", err)
			continue
		}
		left++
	}
	return left
}

// RunMatchLoop periodically attempts to assemble matches for a given mode.
func (m *MatchmakingService) RunMatchLoop(ctx context.Context, mode string) {
	ticker := time.NewTicker(m.cfg.MatchCheckInterval)
	defer ticker.Stop()
	slog.InfoContext(ctx, "matchmaking loop started", "mode", mode)

	for {
		select {
		case <-ticker.C:
			m.tryMatch(ctx, mode)
		case <-ctx.Done():
			slog.InfoContext(ctx, "matchmaking loop stopped", "mode", mode)
			return
		}
	}
}

func (m *MatchmakingService) tryMatch(ctx context.Context, mode string) {
	entries, err := m.store.ZRangeWithScores(ctx, KeyMatchQueue(mode))
	if err != nil || len(entries) < m.cfg.PlayersPerMatch {
		return
	}

	baseScore := entries[0].Score
	matched := make([]string, 0, m.cfg.PlayersPerMatch)

	for _, entry := range entries {
		if math.Abs(entry.Score-baseScore) <= float64(m.cfg.MaxSkillDiff) {
			matched = append(matched, entry.Member)
		}
		if len(matched) == m.cfg.PlayersPerMatch {
			break
		}
	}

	if len(matched) < m.cfg.PlayersPerMatch {
		return
	}

	if err := m.store.ZRem(ctx, KeyMatchQueue(mode), matched...); err != nil {
		slog.ErrorContext(ctx, "failed to remove matched players from queue", "err", err)
		return
	}

	matchID := uuid.New().String()
	slog.InfoContext(ctx, "match found", "matchID", matchID, "players", matched, "mode", mode)

	handle, err := m.provisioner.Provision(ctx, ProvisionRequest{
		MatchID: matchID,
		Mode:    mode,
		Players: matched,
	})
	if err != nil {
		slog.ErrorContext(ctx, "provisioning failed, requeuing players", "matchID", matchID, "err", err)
		for _, uid := range matched {
			if rqErr := m.store.ZAdd(ctx, KeyMatchQueue(mode), baseScore, uid); rqErr != nil {
				slog.WarnContext(ctx, "requeue after provision failure failed", "userID", uid, "err", rqErr)
			}
		}
		return
	}

	m.publishMatchFound(ctx, matched, MatchFoundEvent{
		MatchID:    matchID,
		ServerAddr: fmt.Sprintf("%s:%d", handle.IP, handle.Port),
		S2SToken:   handle.S2SToken,
		Players:    matched,
		Mode:       mode,
	})
}

func (m *MatchmakingService) publishMatchFound(ctx context.Context, playerIDs []string, event MatchFoundEvent) {
	envelope := matchAnnouncement{
		TargetUserIDs: playerIDs,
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

func (m *MatchmakingService) isInQueue(ctx context.Context, userID, mode string) (bool, error) {
	return m.store.ZExists(ctx, KeyMatchQueue(mode), userID)
}
