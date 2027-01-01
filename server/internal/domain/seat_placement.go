package domain

import (
	"errors"
	"fmt"
	"slices"
)

var (
	ErrSeatNotPlanned   = errors.New("the plan has no such seat")
	ErrSeatLevelUnknown = errors.New("the level of the session is not known, and the seat has a limit on it")
	ErrSeatLevelOutside = errors.New("the level of the session is outside the limits of the seat")
	ErrSeatForLiaison   = errors.New("a liaison session holds no seat")
)

type SeatPlacement struct {
	ByOwner bool
	Level   CognitiveLevel
}

func (levels SeatLevels) Admit(placement SeatPlacement) error {
	if placement.ByOwner || (levels.Lowest == "" && levels.Highest == "") {
		return nil
	}
	ordered := AllCognitiveLevels()
	level := slices.Index(ordered, placement.Level)
	if level < 0 {
		return ErrSeatLevelUnknown
	}
	if levels.Lowest != "" && level < slices.Index(ordered, levels.Lowest) {
		return fmt.Errorf("%w: %s is below %s", ErrSeatLevelOutside, placement.Level, levels.Lowest)
	}
	if levels.Highest != "" && level > slices.Index(ordered, levels.Highest) {
		return fmt.Errorf("%w: %s is above %s", ErrSeatLevelOutside, placement.Level, levels.Highest)
	}
	return nil
}
