package matchmaker

import (
	"errors"
	"fmt"
	"strings"
)

var (
	ErrUnknownMode   = errors.New("unknown game mode")
	ErrUnknownRegion = errors.New("unknown region")
)

// QueueCatalog is the single source of truth for which queues exist.
// Every (mode, region) pair in it gets its own match loop, and only those
// pairs are accepted by JoinQueue — so a player can never sit in a queue
// that nobody processes.
type QueueCatalog struct {
	modes         []string
	regions       []string
	defaultRegion string
	modeSet       map[string]struct{}
	regionSet     map[string]struct{}
}

func normalize(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// NewQueueCatalog validates the configured modes/regions.
// defaultRegion is used when a client sends no region and must be one of regions.
func NewQueueCatalog(modes, regions []string, defaultRegion string) (*QueueCatalog, error) {
	c := &QueueCatalog{
		modeSet:   make(map[string]struct{}),
		regionSet: make(map[string]struct{}),
	}

	for _, m := range modes {
		m = normalize(m)
		if m == "" {
			continue
		}
		if _, dup := c.modeSet[m]; !dup {
			c.modeSet[m] = struct{}{}
			c.modes = append(c.modes, m)
		}
	}

	for _, r := range regions {
		r = normalize(r)
		if r == "" {
			continue
		}
		if _, dup := c.regionSet[r]; !dup {
			c.regionSet[r] = struct{}{}
			c.regions = append(c.regions, r)
		}
	}

	if len(c.modes) == 0 {
		return nil, errors.New("MATCHMAKER_MODES must contain at least one mode")
	}
	if len(c.regions) == 0 {
		return nil, errors.New("MATCHMAKER_REGIONS must contain at least one region")
	}

	c.defaultRegion = normalize(defaultRegion)
	if _, ok := c.regionSet[c.defaultRegion]; !ok {
		return nil, fmt.Errorf("MATCHMAKER_DEFAULT_REGION %q must be one of MATCHMAKER_REGIONS %v",
			defaultRegion, c.regions)
	}

	return c, nil
}

// Modes returns the configured modes (normalized, de-duplicated, in order).
func (c *QueueCatalog) Modes() []string { return append([]string(nil), c.modes...) }

// Regions returns the configured regions (normalized, de-duplicated, in order).
func (c *QueueCatalog) Regions() []string { return append([]string(nil), c.regions...) }

// DefaultRegion returns the region used when the client does not send one.
func (c *QueueCatalog) DefaultRegion() string { return c.defaultRegion }

// Resolve validates mode and region and returns their normalized form.
// An empty region resolves to the default region.
func (c *QueueCatalog) Resolve(mode, region string) (string, string, error) {
	mode = normalize(mode)
	if _, ok := c.modeSet[mode]; !ok {
		return "", "", fmt.Errorf("%w: %q (allowed: %v)", ErrUnknownMode, mode, c.modes)
	}

	region = normalize(region)
	if region == "" {
		region = c.defaultRegion
	}
	if _, ok := c.regionSet[region]; !ok {
		return "", "", fmt.Errorf("%w: %q (allowed: %v)", ErrUnknownRegion, region, c.regions)
	}

	return mode, region, nil
}
