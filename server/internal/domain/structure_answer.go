package domain

type StructureAnswer struct {
	Verdict  StructureVerdict
	Reason   StructureAnswerReason
	Why      string
	WhatToDo string
	Approver CrewMember
	OpenSeat SeatKey
}

func allowGesture(reason StructureAnswerReason) StructureAnswer {
	return StructureAnswer{Verdict: StructureVerdictYes, Reason: reason}
}

func refuseGesture(reason StructureAnswerReason, why, whatToDo string) StructureAnswer {
	return StructureAnswer{Verdict: StructureVerdictNo, Reason: reason, Why: why, WhatToDo: whatToDo}
}
