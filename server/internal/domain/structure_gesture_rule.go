package domain

func JudgeStructureGesture(situation CrewSituation, gesture StructureGesture) StructureAnswer {
	return judgeWhileFilling(situation, gesture, nil)
}

func judgeWhileFilling(situation CrewSituation, gesture StructureGesture, filled []SeatKey) StructureAnswer {
	situation, gesture = situation.classifyAll(gesture)
	switch {
	case gesture.Kind == StructureGestureEnterThread && gesture.Thread.has(gesture.subject()):
		return allowGesture(StructureReasonForeseen)
	case situation.letsOutsideIntoOwnerThread(gesture):
		return situation.refuseOutside(gesture.By, onThread(PlanThreadConstraintParticipants), "This is a thread of the owner: no one from outside enters it.")
	case gesture.By.Party == PlanPartyOwner, gesture.Kind == StructureGestureReply, situation.alertsAbove(gesture):
		return allowGesture(StructureReasonNeverRefused)
	case situation.isStoppedByPause(gesture, filled):
		return situation.refusePaused(gesture.By)
	}
	switch gesture.Kind {
	case StructureGestureOpenThread:
		return judgeOpenThread(situation, gesture)
	case StructureGestureEnterThread:
		return judgeEnterThread(situation, gesture)
	case StructureGestureLeaveThread:
		return judgeLeaveThread(situation, gesture)
	case StructureGestureLaunchSession:
		return judgeLaunchSession(situation, gesture)
	case StructureGestureQuestionOwner:
		return judgeQuestionOwner(situation, gesture)
	case StructureGestureCloseThread:
		return judgeCloseThread(situation, gesture)
	case StructureGestureWake, StructureGestureAlertAbove:
		if gesture.Target.Party == PlanPartyOwner {
			return judgeQuestionOwner(situation, gesture)
		}
		return judgeWake(situation, gesture)
	case StructureGestureRenameThread:
		return judgeRenameThread(situation, gesture)
	case StructureGestureReopenThread:
		return judgeReopenThread(situation, gesture)
	case StructureGestureChangeLevel:
		return judgeChangeLevel(situation, gesture)
	case StructureGestureReply:
	}
	return situation.refuseFixed(gesture.By, StructureGround{}, "The structure does not know this gesture.")
}

func (situation CrewSituation) isOwnerThread(thread CrewThread) bool {
	return thread.isStanding() &&
		situation.Plan.threadOf(thread).hasPresent(PlanParticipant{Party: PlanPartyOwner})
}

func (situation CrewSituation) letsOutsideIntoOwnerThread(gesture StructureGesture) bool {
	return gesture.Kind == StructureGestureEnterThread && gesture.subject().Party == PlanPartyOutside &&
		situation.isOwnerThread(gesture.Thread)
}

func (situation CrewSituation) alertsAbove(gesture StructureGesture) bool {
	base := situation.baseSeat(gesture.By)
	if gesture.Kind != StructureGestureAlertAbove || base == "" {
		return false
	}
	if situation.isHelper(gesture.By) && gesture.Target.Party == PlanPartySeat && gesture.Target.Seat == base {
		return true
	}
	if gesture.Target.Party == PlanPartyOwner {
		return gesture.By.Party == PlanPartySeat && len(situation.Plan.seatsAbove(base)) == 0
	}
	return gesture.Target.Party == PlanPartySeat && situation.Plan.isAbove(gesture.Target.Seat, base)
}
