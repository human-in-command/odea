package domain

import (
	"errors"
	"fmt"

	"odea/shared/apiv3"
)

type SeatLaunch struct {
	ActionID          int64
	LauncherSessionID int64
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
	refuse := func(why, whatToDo, problem string) *Refusal {
		return InvalidInput(apiv3.CodeInvalidField, why, whatToDo, apiv3.FieldProblem{Name: "seat", Problem: problem})
	}
	switch {
	case errors.Is(err, ErrSeatNotPlanned):
		return refuse(fmt.Sprintf("Your structure has no seat %q.", seat),
			"Name a seat directly under yours, or your own, or launch without naming one.", "not in the plan")
	case errors.Is(err, ErrSeatLevelUnknown), errors.Is(err, ErrSeatLevelOutside):
		return refuse(fmt.Sprintf("This launch cannot hold the seat %q: %v.", seat, err),
			"Ask for a level within the limits of the seat, or launch without naming one.", "level outside the limits")
	default:
		return err
	}
}

func LaunchedLevel(tool, modelID, effort string, requestedRank int, choices []LevelModelChoice, legacy []UserLevelOverride) CognitiveLevel {
	if level := ResolveSessionLevel(tool, modelID, effort, choices, legacy); level != "" {
		return CognitiveLevel(level)
	}
	return CognitiveLevel(LevelRoles[requestedRank])
}
