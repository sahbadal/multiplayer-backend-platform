package profile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"golang.org/x/sync/errgroup"
)

func (s *MetaService) LoadInitState(ctx context.Context, userID string) (*InitStateResponse, error) {

	// Cache check
	cached, err := s.getFromCache(ctx, userID)
	if err == nil && cached != nil {
		return cached, nil
	}

	// Data fetching (with parallelism)
	var (
		profile   *ProfileData
		stats     *PlayerStats
		inventory []InventoryItem
		friends   []FriendInfo
	)

	// errgroup handles parallel tasks and prevents leaks
	g, gCtx := errgroup.WithContext(ctx)

	// Task 1: Profile Get/Create
	g.Go(func() error {
		var err error
		profile, err = s.repo.GetPlayerProfile(gCtx, userID)
		if errors.Is(err, ErrProfileNotFound) {

			// Bound checker
			suffix := userID
			if len(userID) >= 6 {
				suffix = userID[:6]
			}
			username := "Player_" + suffix

			if err = s.repo.CreatePlayerProfile(gCtx, userID, username); err != nil {
				return err
			}
			profile, err = s.repo.GetPlayerProfile(gCtx, userID)

		}
		return err
	})

	// Task 2: Stats Get/Create
	g.Go(func() error {
		var err error
		stats, err = s.repo.GetPlayerStats(gCtx, userID)
		if errors.Is(err, ErrStatsNotFound) {
			if err = s.repo.CreatePlayerStats(gCtx, userID); err != nil {
				return err
			}
			stats, err = s.repo.GetPlayerStats(gCtx, userID)

		}
		return err
	})

	// Task 3: Inventory
	g.Go(func() error {
		var err error
		inventory, err = s.repo.GetInventory(gCtx, userID, 100, 0)
		return err
	})

	// Task 4: Friends
	g.Go(func() error {
		var err error
		friends, err = s.repo.GetFriends(gCtx, userID, 100, 0)
		return err
	})

	// Wait for all parallel tasks to finish
	if err := g.Wait(); err != nil {
		return nil, err
	}

	// Post-fetch processing
	loginTime, _ := s.repo.UpdateLastLogin(ctx, userID)
	if profile != nil {
		profile.LastLoginAt = loginTime
	}

	payload := &InitStateResponse{
		Profile:   *profile,
		Stats:     *stats,
		Inventory: inventory,
		Friends:   friends,
	}

	if payload.Inventory == nil {
		payload.Inventory = []InventoryItem{}
	}
	if payload.Friends == nil {
		payload.Friends = []FriendInfo{}
	}

	// Non-fatal cache store
	if err := s.storeInCache(ctx, userID, payload); err != nil {
		slog.WarnContext(ctx, "failed to update profile cache", "error", err)
	}

	return payload, nil
}

// Cache helpers
// Cache key generator
func (s *MetaService) getFromCache(ctx context.Context, userID string) (*InitStateResponse, error) {
	res, err := s.cache.Get(ctx, profileCacheKey(userID))
	if err != nil {
		return nil, err
	}
	var data InitStateResponse
	if err := json.Unmarshal([]byte(res), &data); err != nil {
		return nil, err
	}
	return &data, nil
}

// Cache store (non-blocking, best effort) — called after successful data fetch
func (s *MetaService) storeInCache(ctx context.Context, userID string, payload *InitStateResponse) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}
	return s.cache.Set(ctx, profileCacheKey(userID), string(data), s.profileTTL) // ← SessionStore
}

// Cache invalidation (called on profile update)
func (s *MetaService) InvalidateCache(ctx context.Context, userID string) error {
	return s.cache.Delete(ctx, profileCacheKey(userID)) // ← SessionStore
}
