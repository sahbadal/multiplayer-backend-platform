package matchmaker

import (
	"math"
	"sort"
)

// matchedEntry is one queue entry considered for (or picked into) a match.
type matchedEntry struct {
	Entry       QueueEntry
	Member      string
	Score       float64
	WaitSeconds float64
}

// selectMatch picks the entries for one match, or returns nil.
//
// Every entry is tried as the anchor, longest-waiting first, so a single
// outlier (e.g. the lowest-MMR player) can never block the rest of the queue.
// The allowed skill gap comes from window(anchor wait): the longer someone
// waits, the wider the range of opponents they accept.
func selectMatch(entries []matchedEntry, playersPerMatch int, window func(waitSeconds float64) float64) []matchedEntry {
	if playersPerMatch < 2 || len(entries) < 2 {
		return nil
	}

	anchors := make([]matchedEntry, len(entries))
	copy(anchors, entries)
	sort.SliceStable(anchors, func(i, j int) bool {
		if anchors[i].WaitSeconds != anchors[j].WaitSeconds {
			return anchors[i].WaitSeconds > anchors[j].WaitSeconds
		}
		return anchors[i].Score < anchors[j].Score
	})

	for _, anchor := range anchors {
		if picked := fillAround(anchor, entries, playersPerMatch, window(anchor.WaitSeconds)); picked != nil {
			return picked
		}
	}
	return nil
}

// fillAround builds a match around anchor from entries within maxDiff of its
// score, closest skill first. A player is never picked twice (e.g. queued
// solo and in a party at the same time).
func fillAround(anchor matchedEntry, entries []matchedEntry, playersPerMatch int, maxDiff float64) []matchedEntry {
	if len(anchor.Entry.PlayerIDs) > playersPerMatch {
		return nil
	}

	others := make([]matchedEntry, 0, len(entries))
	for _, e := range entries {
		if e.Member == anchor.Member {
			continue
		}
		if math.Abs(e.Score-anchor.Score) > maxDiff {
			continue
		}
		others = append(others, e)
	}

	sort.SliceStable(others, func(i, j int) bool {
		di := math.Abs(others[i].Score - anchor.Score)
		dj := math.Abs(others[j].Score - anchor.Score)
		if di != dj {
			return di < dj
		}
		return others[i].WaitSeconds > others[j].WaitSeconds
	})

	picked := []matchedEntry{anchor}
	seen := make(map[string]struct{}, playersPerMatch)
	for _, id := range anchor.Entry.PlayerIDs {
		seen[id] = struct{}{}
	}

	for _, e := range others {
		if len(seen) == playersPerMatch {
			break
		}
		if len(seen)+len(e.Entry.PlayerIDs) > playersPerMatch {
			continue
		}
		if containsAny(seen, e.Entry.PlayerIDs) {
			continue
		}
		picked = append(picked, e)
		for _, id := range e.Entry.PlayerIDs {
			seen[id] = struct{}{}
		}
	}

	if len(seen) != playersPerMatch || len(picked) < 2 {
		return nil
	}
	return picked
}

func containsAny(set map[string]struct{}, ids []string) bool {
	for _, id := range ids {
		if _, ok := set[id]; ok {
			return true
		}
	}
	return false
}
