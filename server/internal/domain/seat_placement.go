package domain

import "errors"

var (
	ErrSeatNotPlanned = errors.New("the plan has no such seat")
	ErrSeatForLiaison = errors.New("a liaison session holds no seat")
)

type SeatPlacement struct {
	ByOwner bool
	Level   CognitiveLevel
}

func (work CrewWork) JudgePlacement(key SeatKey, placement SeatPlacement) error {
	if _, planned := work.Situation.Plan.seat(key); !planned {
		return ErrSeatNotPlanned
	}
	if work.Mode != CrewBlocks {
		return nil
	}
	placer := CrewMember{Party: PlanPartySeat, Seat: key}
	if placement.ByOwner {
		placer = CrewMember{Party: PlanPartyOwner, Account: work.Situation.Owner}
	}
	answer := JudgeStructureGesture(work.Situation, StructureGesture{
		Kind:   StructureGestureLaunchSession,
		By:     placer,
		Target: CrewMember{Party: PlanPartySeat, Seat: key},
		Level:  placement.Level,
	})
	if refusal := answer.GestureRefusal(); refusal != nil {
		return refusal
	}
	return nil
}

func (work CrewWork) AdmitsReturn(seat, countsFor SeatKey, level, ceiling CognitiveLevel) bool {
	if !work.Situation.HasFreePlace(seat, countsFor) {
		return false
	}
	if work.Mode != CrewBlocks {
		return true
	}
	if seat == "" {
		return isLevelWithin(level, SeatLevels{Highest: firstKnownLevel(ceiling)})
	}
	planned, known := work.Situation.Plan.seat(seat)
	return known && isLevelWithin(level, planned.Levels)
}
