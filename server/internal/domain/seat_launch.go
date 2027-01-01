package domain

import (
	"errors"
	"fmt"

	"odea/shared/apiv3"
)

type SeatLaunch struct {
	ActionID          int64
	LauncherSessionID int64
	OwnerUserID       int64
	CrewID            int64
	Seat              SeatKey
	Level             CognitiveLevel
}

func (seat Seat) TakesLaunch(launcher SeatKey, level CognitiveLevel) (bool, error) {
	switch {
	case seat.Key == "":
		return false, ErrSeatNotPlanned
	case launcher == "" || (seat.Above != launcher && seat.Key != launcher):
		return false, nil
	}
	err := seat.Levels.Admit(SeatPlacement{Level: level})
	return err == nil, err
}

func SeatLaunchRefusal(seat SeatKey, err error) error {
	if !errors.Is(err, ErrSeatNotPlanned) {
		return err
	}
	return InvalidInput(apiv3.CodeInvalidField, fmt.Sprintf("Your structure has no seat %q.", seat),
		"Name a seat directly under yours, or your own, or launch without naming one.",
		apiv3.FieldProblem{Name: "seat", Problem: "not in the plan"})
}

func LaunchedLevel(tool, modelID, effort string, requestedRank int, choices []LevelModelChoice, legacy []UserLevelOverride) CognitiveLevel {
	if level := ResolveSessionLevel(tool, modelID, effort, choices, legacy); level != "" {
		return CognitiveLevel(level)
	}
	return CognitiveLevel(LevelRoles[requestedRank])
}
