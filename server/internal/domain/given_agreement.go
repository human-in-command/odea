package domain

import (
	"math"
	"slices"
)

type GivenAgreement struct {
	CrewID int64
	By     CrewMember
}

func (agreement CrewAgreement) Given() GivenAgreement {
	given := GivenAgreement{CrewID: agreement.CrewID, By: CrewMember{Party: PlanPartySeat, Seat: agreement.Approver.Seat}}
	if agreement.AnsweredByUser != 0 {
		given.By = CrewMember{Party: PlanPartyOwner}
	}
	return given
}

func (work CrewWork) isAgreed(asked AskedGesture, around GestureSurroundings) bool {
	return slices.ContainsFunc(asked.Given, func(given GivenAgreement) bool {
		return given.CrewID == work.CrewID && work.isCoveredBy(given.By, asked, around)
	})
}

func (work CrewWork) isCoveredBy(approver CrewMember, asked AskedGesture, around GestureSurroundings) bool {
	if approver.Party == PlanPartyOwner {
		return true
	}
	work.Situation.Sessions = append(slices.Clone(work.Situation.Sessions), CrewSession{Lineage: math.MinInt64, Seat: approver.Seat, CanAnswer: true})
	answer := work.judgeBlocking(asked, around)
	lowest := answer.Approver
	return approver.Seat != "" && answer.Verdict == StructureVerdictAgreement && lowest.Party == PlanPartySeat &&
		(lowest.Seat == approver.Seat || work.Situation.Plan.isAbove(approver.Seat, lowest.Seat))
}
