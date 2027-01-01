package domain

type StructureAnswer struct {
	Verdict  StructureVerdict
	Reason   StructureAnswerReason
	Ground   StructureGround
	Why      string
	WhatToDo string
	Approver CrewMember
	OpenSeat SeatKey
}

func allowGesture(reason StructureAnswerReason) StructureAnswer {
	return StructureAnswer{Verdict: StructureVerdictYes, Reason: reason}
}

func refuseGesture(reason StructureAnswerReason, ground StructureGround, why, whatToDo string) StructureAnswer {
	return StructureAnswer{Verdict: StructureVerdictNo, Reason: reason, Ground: ground, Why: why, WhatToDo: whatToDo}
}
