package domain

type NeededAgreement struct {
	Refusal     *Refusal
	CrewID      int64
	StructureID int64
	Version     int
	Gesture     StructureGestureKind
	Ground      StructureGround
	Thread      int64
	Asker       CrewMember
	Approver    CrewMember
	Why         string
}

func (needed *NeededAgreement) Error() string { return needed.Refusal.Error() }

func (needed *NeededAgreement) Unwrap() error { return needed.Refusal }

func (work CrewWork) Settle(asked AskedGesture, around GestureSurroundings) error {
	answer := work.Judge(asked, around)
	refusal := answer.GestureRefusal()
	if refusal == nil || (answer.Verdict == StructureVerdictAgreement && asked.IsAgreed) {
		return nil
	}
	asker := work.Situation.classify(around.author(asked, work.CrewID))
	if answer.Verdict != StructureVerdictAgreement || asker.Party == PlanPartyOutside {
		return refusal
	}
	return &NeededAgreement{
		Refusal: refusal, CrewID: work.CrewID, StructureID: work.StructureID, Version: work.Version, Gesture: asked.Kind,
		Ground: answer.Ground, Thread: asked.Thread, Asker: asker, Approver: answer.Approver, Why: answer.Why,
	}
}
