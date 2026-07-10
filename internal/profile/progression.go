package profile

func CalculateLevelFromXP(xp int64) int {
	if xp < 0 {
		return 1
	}

	// Simple production-safe starter curve:
	// Level 1: 0-999 XP
	// Level 2: 1000-1999 XP
	// Level 3: 2000-2999 XP
	return int(xp/1000) + 1
}
