package domain

import (
	"math"
	"slices"
)

type GivenAgreement struct {
	CrewID int64
	By     CrewMember
}

func (work CrewWork) isAgreed(asked AskedGesture, around GestureSurroundings) bool {
	given := asked.Given
	switch {
	case asked.IsAgreed:
		return true
	case given.CrewID != work.CrewID:
		return false
	case given.By.Party == PlanPartyOwner:
		return true
	case given.By.Seat == "":
		return false
	}
	work.Situation.Sessions = append(slices.Clone(work.Situation.Sessions), CrewSession{Lineage: math.MinInt64, Seat: given.By.Seat, CanAnswer: true})
	answer := JudgeStructureGestures(work.Situation, work.gesturesOf(asked, around))
	lowest := answer.Approver
	return answer.Verdict == StructureVerdictAgreement && lowest.Party == PlanPartySeat &&
		(lowest.Seat == given.By.Seat || work.Situation.Plan.isAbove(given.By.Seat, lowest.Seat))
}
