package domain

import "slices"

func (situation CrewSituation) isStoppedByPause(gesture StructureGesture, filled []SeatKey) bool {
	if !situation.IsPaused() || !situation.isConcernedBy(gesture) || situation.reachesTop(gesture) {
		return false
	}
	isFilled := func(member CrewMember) bool {
		return !situation.PausedManually && isSeatMember(member) && slices.Contains(filled, member.Seat)
	}
	switch gesture.Kind {
	case StructureGestureOpenThread:
		if situation.PausedManually {
			return true
		}
		isOther := func(named CrewMember) bool { return !isFilled(named) && !named.isSame(gesture.By) }
		return !slices.ContainsFunc(gesture.Named, isFilled) || slices.ContainsFunc(gesture.Named, isOther)
	case StructureGestureEnterThread:
		if situation.PausedManually {
			return true
		}
		return !isFilled(gesture.subject())
	case StructureGestureReopenThread:
		return true
	case StructureGestureLaunchSession:
		if situation.PausedManually {
			return true
		}
		return !situation.lacks(gesture.Target.Seat)
	case StructureGestureWake, StructureGestureAlertAbove:
		return gesture.Target.Party != PlanPartyOwner && !gesture.wakesOnlyItself()
	case StructureGestureLeaveThread, StructureGestureQuestionOwner, StructureGestureCloseThread,
		StructureGestureRenameThread, StructureGestureChangeLevel, StructureGestureReply:
	}
	return false
}

func (situation CrewSituation) isConcernedBy(gesture StructureGesture) bool {
	isHeldByEither := situation.baseSeat(gesture.By) != "" || situation.baseSeat(gesture.Target) != ""
	isWake := gesture.Kind == StructureGestureWake || gesture.Kind == StructureGestureAlertAbove
	if isWake && gesture.Target != (CrewMember{}) {
		return isHeldByEither
	}
	return isHeldByEither || slices.ContainsFunc(gesture.Named, func(named CrewMember) bool { return situation.baseSeat(named) != "" }) ||
		gesture.Thread.concernsCrew()
}

func (situation CrewSituation) reachesTop(gesture StructureGesture) bool {
	seat, known := situation.Plan.seat(gesture.Target.Seat)
	if !known || seat.Above != "" || gesture.By.Party != PlanPartyOwnerAgents || situation.isHelper(gesture.By) {
		return false
	}
	isOther := func(named CrewMember) bool {
		return !named.isSame(gesture.By) && (!isSeatMember(named) || named.Seat != seat.Key)
	}
	switch gesture.Kind {
	case StructureGestureOpenThread:
		return !slices.ContainsFunc(gesture.Named, isOther)
	case StructureGestureWake:
		return gesture.Thread.has(gesture.By) && gesture.Thread.reaches(gesture.Target)
	case StructureGestureEnterThread, StructureGestureReopenThread, StructureGestureLaunchSession,
		StructureGestureAlertAbove, StructureGestureLeaveThread, StructureGestureQuestionOwner,
		StructureGestureCloseThread, StructureGestureRenameThread, StructureGestureChangeLevel, StructureGestureReply:
	}
	return false
}

func (situation CrewSituation) seatsFilledBy(gestures []StructureGesture) []SeatKey {
	if situation.PausedManually {
		return nil
	}
	var filled []SeatKey
	for _, gesture := range gestures {
		if gesture.Kind == StructureGestureLaunchSession && situation.lacks(gesture.Target.Seat) {
			filled = append(filled, gesture.Target.Seat)
		}
	}
	return filled
}
