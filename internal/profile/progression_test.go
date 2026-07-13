package profile

import (
	"math"
	"testing"
)

func TestCalculateLevelFromXP(t *testing.T) {
	tests := []struct {
		name          string
		xp            int64
		expectedLevel int
	}{
		{
			name:          "negative xp returns level one",
			xp:            -100,
			expectedLevel: 1,
		},
		{
			name:          "zero xp returns level one",
			xp:            0,
			expectedLevel: 1,
		},
		{
			name:          "below level two threshold",
			xp:            999,
			expectedLevel: 1,
		},
		{
			name:          "exact level two threshold",
			xp:            1_000,
			expectedLevel: 2,
		},
		{
			name:          "between level two and three",
			xp:            2_000,
			expectedLevel: 2,
		},
		{
			name:          "exact level three threshold",
			xp:            2_500,
			expectedLevel: 3,
		},
		{
			name:          "exact level ten threshold",
			xp:            32_000,
			expectedLevel: 10,
		},
		{
			name:          "below level eleven threshold",
			xp:            41_999,
			expectedLevel: 10,
		},
		{
			name:          "exact level eleven threshold",
			xp:            42_000,
			expectedLevel: 11,
		},
		{
			name:          "exact level twelve threshold",
			xp:            52_000,
			expectedLevel: 12,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CalculateLevelFromXP(tt.xp)

			if got != tt.expectedLevel {
				t.Fatalf(
					"CalculateLevelFromXP(%d) = %d; expected %d",
					tt.xp,
					got,
					tt.expectedLevel,
				)
			}
		})
	}
}

func TestXPRequiredForLevel(t *testing.T) {
	tests := []struct {
		level      int
		expectedXP int64
	}{
		{level: 1, expectedXP: 0},
		{level: 2, expectedXP: 1_000},
		{level: 3, expectedXP: 2_500},
		{level: 5, expectedXP: 7_000},
		{level: 10, expectedXP: 32_000},
		{level: 11, expectedXP: 42_000},
		{level: 12, expectedXP: 52_000},
	}

	for _, tt := range tests {
		t.Run("level", func(t *testing.T) {
			got := XPRequiredForLevel(tt.level)

			if got != tt.expectedXP {
				t.Fatalf(
					"XPRequiredForLevel(%d) = %d; expected %d",
					tt.level,
					got,
					tt.expectedXP,
				)
			}
		})
	}
}

func TestBuildProgression(t *testing.T) {
	tests := []struct {
		name               string
		xp                 int64
		expectedLevel      int
		expectedCurrentXP  int64
		expectedNextXP     int64
		expectedProgressXP int64
		expectedRequiredXP int64
		expectedPercent    float64
	}{
		{
			name:               "start of level one",
			xp:                 0,
			expectedLevel:      1,
			expectedCurrentXP:  0,
			expectedNextXP:     1_000,
			expectedProgressXP: 0,
			expectedRequiredXP: 1_000,
			expectedPercent:    0,
		},
		{
			name:               "halfway through level one",
			xp:                 500,
			expectedLevel:      1,
			expectedCurrentXP:  0,
			expectedNextXP:     1_000,
			expectedProgressXP: 500,
			expectedRequiredXP: 1_000,
			expectedPercent:    50,
		},
		{
			name:               "start of level two",
			xp:                 1_000,
			expectedLevel:      2,
			expectedCurrentXP:  1_000,
			expectedNextXP:     2_500,
			expectedProgressXP: 0,
			expectedRequiredXP: 1_500,
			expectedPercent:    0,
		},
		{
			name:               "halfway through level two",
			xp:                 1_750,
			expectedLevel:      2,
			expectedCurrentXP:  1_000,
			expectedNextXP:     2_500,
			expectedProgressXP: 750,
			expectedRequiredXP: 1_500,
			expectedPercent:    50,
		},
		{
			name:               "negative xp is clamped",
			xp:                 -500,
			expectedLevel:      1,
			expectedCurrentXP:  0,
			expectedNextXP:     1_000,
			expectedProgressXP: 0,
			expectedRequiredXP: 1_000,
			expectedPercent:    0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BuildProgression(tt.xp)

			if got.Level != tt.expectedLevel {
				t.Fatalf("level = %d; expected %d", got.Level, tt.expectedLevel)
			}

			if got.TotalXP != maxInt64(tt.xp, 0) {
				t.Fatalf("total xp = %d; expected %d", got.TotalXP, maxInt64(tt.xp, 0))
			}

			if got.CurrentLevelXP != tt.expectedCurrentXP {
				t.Fatalf(
					"current level xp = %d; expected %d",
					got.CurrentLevelXP,
					tt.expectedCurrentXP,
				)
			}

			if got.NextLevelXP != tt.expectedNextXP {
				t.Fatalf(
					"next level xp = %d; expected %d",
					got.NextLevelXP,
					tt.expectedNextXP,
				)
			}

			if got.ProgressXP != tt.expectedProgressXP {
				t.Fatalf(
					"progress xp = %d; expected %d",
					got.ProgressXP,
					tt.expectedProgressXP,
				)
			}

			if got.RequiredXP != tt.expectedRequiredXP {
				t.Fatalf(
					"required xp = %d; expected %d",
					got.RequiredXP,
					tt.expectedRequiredXP,
				)
			}

			if math.Abs(got.ProgressPercentage-tt.expectedPercent) > 0.001 {
				t.Fatalf(
					"progress percentage = %.2f; expected %.2f",
					got.ProgressPercentage,
					tt.expectedPercent,
				)
			}
		})
	}
}

func maxInt64(value, minimum int64) int64 {
	if value < minimum {
		return minimum
	}

	return value
}
