package domain

import "odea/shared/apiv3"

type StoppedGesture struct {
	Refusal  *Refusal
	Observed []StructureObservation
	Needed   *NeededAgreement
}

func (stopped *StoppedGesture) Error() string { return stopped.Refusal.Error() }

func (stopped *StoppedGesture) Unwrap() error { return stopped.Refusal }

func (stopped *StoppedGesture) WithoutAgreement() *Refusal {
	if stopped.Needed == nil {
		return stopped.Refusal
	}
	if stopped.Needed.Gesture == StructureGestureQuestionOwner {
		return Conflict(apiv3.CodeStructureRefuses, stopped.Needed.Why,
			"Deliver the document without choices, which asks nothing, then ask your question in writing: "+
				"it will wait for the agreement of "+stopped.Needed.Approver.describe()+".")
	}
	return Conflict(apiv3.CodeStructureRefuses, stopped.Needed.Why,
		"Propose a change to the structure, or ask "+stopped.Needed.Approver.describe()+" to do it.")
}

func (stopped *StoppedGesture) WithoutSession() *Refusal {
	if stopped.Needed == nil {
		return stopped.Refusal
	}
	return Conflict(apiv3.CodeStructureRefuses, stopped.Needed.Why,
		"Do it from the Odea screen, or from an agent session: Odea then asks for the agreement.")
}

func (work CrewWork) Settle(asked AskedGesture, around GestureSurroundings) *StoppedGesture {
	answer := work.Judge(asked, around)
	refusal := answer.GestureRefusal()
	if refusal == nil || (answer.Verdict == StructureVerdictAgreement && work.isAgreed(asked, around)) {
		return nil
	}
	asker := work.Situation.classify(around.author(asked, work.CrewID))
	stopped := &StoppedGesture{Refusal: refusal, Observed: work.answers(asked, around)}
	switch {
	case answer.Verdict != StructureVerdictAgreement:
	case asker.Party == PlanPartyOutside:
		stopped.Refusal = Conflict(apiv3.CodeStructureRefuses, "This is not open to the outside.", outsideWaits)
	default:
		asker.Seat = work.Situation.baseSeat(asker)
		stopped.Needed = &NeededAgreement{
			OwnerUserID: work.Situation.Owner, CrewID: work.CrewID, StructureID: work.StructureID, Version: work.Version,
			Gesture: asked.Kind.asJudged(), Ground: answer.Ground, Thread: asked.Thread, Asker: asker, Approver: answer.Approver, Why: answer.Why,
			Approvers: work.Situation.ableToAgree(answer.Approver.Seat, asker), Targets: around.targetsOf(asked, work.Situation.Owner, work.Situation.Plan),
		}
	}
	return stopped
}

func (work CrewWork) StopsUnread(asked AskedGesture) bool {
	isOwner := asked.Person != 0 && asked.Person == work.Situation.Owner
	isFree := isOwner || asked.isNeverStopped() || asked.Kind == StructureGestureReply || asked.Kind == StructureGestureAlertAbove
	return work.Mode == CrewBlocks && !isFree
}
