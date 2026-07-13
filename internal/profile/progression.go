package profile

// LevelDefinition defines the total lifetime XP required to reach a level.
type LevelDefinition struct {
	Level      int
	RequiredXP int64
}

// Starter progression curve.
var levelDefinitions = []LevelDefinition{
	{Level: 1, RequiredXP: 0},
	{Level: 2, RequiredXP: 1_000},
	{Level: 3, RequiredXP: 2_500},
	{Level: 4, RequiredXP: 4_500},
	{Level: 5, RequiredXP: 7_000},
	{Level: 6, RequiredXP: 10_000},
	{Level: 7, RequiredXP: 14_000},
	{Level: 8, RequiredXP: 19_000},
	{Level: 9, RequiredXP: 25_000},
	{Level: 10, RequiredXP: 32_000},
}

// CalculateLevelFromXP returns the highest level reached using lifetime XP.
func CalculateLevelFromXP(xp int64) int {
	if xp <= 0 {
		return 1
	}

	level := 1

	for _, definition := range levelDefinitions {
		if xp < definition.RequiredXP {
			return level
		}

		level = definition.Level
	}

	last := levelDefinitions[len(levelDefinitions)-1]
	const xpPerExtraLevel int64 = 10_000
	extraXP := xp - last.RequiredXP
	extraLevels := int(extraXP / xpPerExtraLevel)
	return last.Level + extraLevels
}

// XPRequiredForLevel returns total lifetime XP required to reach the level.
func XPRequiredForLevel(level int) int64 {
	if level <= 1 {
		return 0
	}

	for _, definition := range levelDefinitions {
		if definition.Level == level {
			return definition.RequiredXP
		}
	}

	last := levelDefinitions[len(levelDefinitions)-1]

	const xpPerExtraLevel int64 = 10_000
	extraLevels := int64(level - last.Level)

	return last.RequiredXP + extraLevels*xpPerExtraLevel
}

// BuildProgression returns UI-friendly progression information.
func BuildProgression(xp int64) ProgressionState {
	if xp < 0 {
		xp = 0
	}

	level := CalculateLevelFromXP(xp)
	currentLevelXP := XPRequiredForLevel(level)
	nextLevelXP := XPRequiredForLevel(level + 1)

	progressXP := xp - currentLevelXP
	requiredXP := nextLevelXP - currentLevelXP

	var progressPercent float64
	if requiredXP > 0 {
		progressPercent = float64(progressXP) / float64(requiredXP) * 100
	}

	if progressPercent < 0 {
		progressPercent = 0
	}
	if progressPercent > 100 {
		progressPercent = 100
	}

	return ProgressionState{
		Level:              level,
		TotalXP:            xp,
		CurrentLevelXP:     currentLevelXP,
		NextLevelXP:        nextLevelXP,
		ProgressXP:         progressXP,
		RequiredXP:         requiredXP,
		ProgressPercentage: progressPercent,
	}
}
