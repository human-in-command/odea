package domain

import "slices"

type CrewThread struct {
	ID          int64
	Key         PlanThreadKey
	OpenedBy    SeatKey
	AboveOpener []SeatKey
	End         PlanThreadEnd
	Present     []CrewMember
	Answers     []CrewAnswer
}

func (thread CrewThread) isNamed() bool { return thread.End.Kind != "" }

func (thread CrewThread) isStanding() bool { return thread.End.Kind == PlanThreadEndsNever }

func (thread CrewThread) has(member CrewMember) bool {
	return slices.ContainsFunc(thread.Present, member.isSame)
}

func (thread CrewThread) reaches(member CrewMember) bool {
	return thread.has(member) || (member.Lineage == 0 && thread.hasColleagueOf(member))
}

func (thread CrewThread) concernsCrew() bool {
	return thread.Key != "" || thread.OpenedBy != "" || slices.ContainsFunc(thread.Present, isSeatMember)
}

func (thread CrewThread) hasColleagueOf(member CrewMember) bool {
	return member.Party == PlanPartySeat && slices.ContainsFunc(thread.Present, func(present CrewMember) bool {
		return present.Party == PlanPartySeat && present.Seat == member.Seat && !present.isSame(member)
	})
}

func (thread CrewThread) isAnswered() bool {
	return slices.ContainsFunc(thread.Answers, func(answer CrewAnswer) bool {
		if answer.IsAutomatic || (answer.By.Party == PlanPartySeat && answer.By.Seat == thread.OpenedBy) {
			return false
		}
		if answer.Asked.Party == PlanPartyOwner {
			return thread.End.Owner && answer.By.Party == PlanPartyOwner
		}
		return answer.Asked.Party == PlanPartySeat && answer.Asked.Seat != thread.OpenedBy &&
			slices.Contains(thread.End.Seats, answer.Asked.Seat)
	})
}
