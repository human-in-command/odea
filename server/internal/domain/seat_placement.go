package domain

import "errors"

var (
	ErrSeatLevelUnknown = errors.New("the level of the session is not known, and the seat has a limit on it")
	ErrSeatForLiaison   = errors.New("a liaison session holds no seat")
)

type SeatPlacement struct {
	ByOwner bool
	Level   CognitiveLevel
}

func (levels SeatLevels) Admit(placement SeatPlacement) error {
	limited := levels.Lowest != "" || levels.Highest != ""
	if limited && placement.Level == "" && !placement.ByOwner {
		return ErrSeatLevelUnknown
	}
	return nil
}
