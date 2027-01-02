package domain

type ReinforcementLaunchRequest struct {
	OwnerUserID   int64
	CrewID        int64
	Seat          SeatKey
	Levels        SeatLevels
	Level         CognitiveLevel
	Target        ReinforcementTarget
	Role          string
	Brief         string
	Reinforcement ReinforcementLaunch
}
