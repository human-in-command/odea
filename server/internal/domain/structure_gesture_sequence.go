package domain

import "slices"

func JudgeStructureGestures(situation CrewSituation, gestures []StructureGesture) StructureAnswer {
	whole := allowGesture(StructureReasonNotConcerned)
	filled := situation.seatsFilledBy(gestures)
	var entered []StructureGesture
	for _, gesture := range gestures {
		for _, entry := range entered {
			if gesture.Thread.ID != 0 && gesture.Thread.ID == entry.Thread.ID {
				gesture.Thread.Present = append(slices.Clone(gesture.Thread.Present), entry.subject())
			}
		}
		answer := judgeWhileFilling(situation, gesture, filled)
		switch {
		case answer.Verdict == StructureVerdictNo:
			return answer
		case whole.Verdict == StructureVerdictYes:
			whole = answer
		case answer.Verdict == StructureVerdictAgreement:
			whole = situation.needAgreement(situation.classify(gesture.By), whole.Ground, agreementScope{
				atOrAbove: []SeatKey{whole.Approver.Seat, answer.Approver.Seat},
				owner:     whole.Approver.Party == PlanPartyOwner || answer.Approver.Party == PlanPartyOwner,
			}, whole.Why+" "+answer.Why)
		}
		if gesture.Kind == StructureGestureEnterThread {
			entered = append(entered, gesture)
		}
		situation = situation.after(gesture)
	}
	return whole
}

func (situation CrewSituation) after(gesture StructureGesture) CrewSituation {
	switch gesture.Kind {
	case StructureGestureOpenThread:
		_, classified := situation.classifyAll(gesture)
		opener, template := situation.openingOf(classified)
		opened := CrewThread{
			Key: template, OpenedBy: opener, End: findPlanThread(situation.Plan.Templates, template).End,
			Present: append([]CrewMember{gesture.By}, gesture.Named...),
		}
		if !opened.isNamed() {
			opened.End.Kind = PlanThreadEndsFreely
		}
		situation.Threads = append(slices.Clone(situation.Threads), opened)
	case StructureGestureReopenThread:
		situation.Threads = append(slices.Clone(situation.Threads), gesture.Thread)
	case StructureGestureLaunchSession:
		launched := CrewSession{Seat: gesture.Target.Seat, LaunchedBy: gesture.By.Lineage, Level: gesture.Level}
		if launched.Seat == "" {
			launched.Under = situation.baseSeat(situation.classify(gesture.By))
		}
		situation.Sessions = append(slices.Clone(situation.Sessions), launched)
	case StructureGestureEnterThread, StructureGestureLeaveThread, StructureGestureQuestionOwner,
		StructureGestureCloseThread, StructureGestureWake, StructureGestureRenameThread,
		StructureGestureChangeLevel, StructureGestureReply, StructureGestureAlertAbove:
	}
	return situation
}
