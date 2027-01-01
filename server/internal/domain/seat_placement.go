package domain

import (
	"errors"
	"slices"
)

var (
	ErrSeatNotPlanned   = errors.New("the plan has no such seat")
	ErrSeatLevelUnknown = errors.New("the level of the session is not known, and the seat has a limit on it")
	ErrSeatForLiaison   = errors.New("a liaison session holds no seat")
)

type SeatPlacement struct {
	ByOwner bool
	Level   CognitiveLevel
}

func (levels SeatLevels) Admit(placement SeatPlacement) error {
	unlimited := levels.Lowest == "" && levels.Highest == ""
	if placement.ByOwner || unlimited || slices.Contains(AllCognitiveLevels(), placement.Level) {
		return nil
	}
	return ErrSeatLevelUnknown
}
