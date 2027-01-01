package domain

type SeatLaunch struct {
	ActionID          int64
	LauncherSessionID int64
	Seat              SeatKey
	Level             CognitiveLevel
}

func (seat Seat) LaunchedFrom(launcher SeatKey, level CognitiveLevel) bool {
	if launcher == "" || seat.Key == "" {
		return false
	}
	return (seat.Above == launcher || seat.Key == launcher) && seat.Levels.Admit(SeatPlacement{Level: level}) == nil
}

func LaunchedLevel(tool, modelID, effort string, requestedRank int, choices []LevelModelChoice, legacy []UserLevelOverride) CognitiveLevel {
	if level := ResolveSessionLevel(tool, modelID, effort, choices, legacy); level != "" {
		return CognitiveLevel(level)
	}
	return CognitiveLevel(LevelRoles[requestedRank])
}
