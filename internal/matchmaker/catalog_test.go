package matchmaker

import (
	"errors"
	"testing"
)

func testCatalog(t *testing.T) *QueueCatalog {
	t.Helper()
	c, err := NewQueueCatalog([]string{"casual", "ranked"}, []string{"local", "asia"}, "local")
	if err != nil {
		t.Fatalf("NewQueueCatalog: %v", err)
	}
	return c
}

func TestNewQueueCatalog_NormalizesAndDedupes(t *testing.T) {
	c, err := NewQueueCatalog([]string{" Casual", "casual", "RANKED", ""}, []string{"Asia ", "asia", "eu"}, " ASIA")
	if err != nil {
		t.Fatalf("NewQueueCatalog: %v", err)
	}
	if got := c.Modes(); len(got) != 2 || got[0] != "casual" || got[1] != "ranked" {
		t.Fatalf("unexpected modes: %v", got)
	}
	if got := c.Regions(); len(got) != 2 || got[0] != "asia" || got[1] != "eu" {
		t.Fatalf("unexpected regions: %v", got)
	}
	if c.DefaultRegion() != "asia" {
		t.Fatalf("unexpected default region: %q", c.DefaultRegion())
	}
}

func TestNewQueueCatalog_InvalidConfig(t *testing.T) {
	cases := []struct {
		name          string
		modes         []string
		regions       []string
		defaultRegion string
	}{
		{"no modes", nil, []string{"local"}, "local"},
		{"no regions", []string{"casual"}, nil, "local"},
		{"default not in regions", []string{"casual"}, []string{"asia", "eu"}, "local"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewQueueCatalog(tc.modes, tc.regions, tc.defaultRegion); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestQueueCatalog_Resolve(t *testing.T) {
	c := testCatalog(t)

	cases := []struct {
		name       string
		mode       string
		region     string
		wantMode   string
		wantRegion string
		wantErr    error
	}{
		{"valid", "casual", "asia", "casual", "asia", nil},
		{"empty region uses default", "ranked", "", "ranked", "local", nil},
		{"normalizes case and spaces", " Ranked ", " ASIA ", "ranked", "asia", nil},
		{"unknown mode", "battle-royale", "asia", "", "", ErrUnknownMode},
		{"unknown region", "casual", "mars", "", "", ErrUnknownRegion},
		{"empty mode", "", "asia", "", "", ErrUnknownMode},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mode, region, err := c.Resolve(tc.mode, tc.region)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected %v, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if mode != tc.wantMode || region != tc.wantRegion {
				t.Fatalf("got %q/%q, want %q/%q", mode, region, tc.wantMode, tc.wantRegion)
			}
		})
	}
}
