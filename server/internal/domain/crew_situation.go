package domain

import "slices"

type CrewSituation struct {
	CrewID         int64
	IsShared       bool
	Plan           StructurePlan
	Owner          int64
	Sessions       []CrewSession
	Threads        []CrewThread
	Absences       []CrewAbsence
	PausedManually bool
}

func (situation CrewSituation) session(lineage int64) CrewSession {
	index := slices.IndexFunc(situation.Sessions, func(session CrewSession) bool { return lineage != 0 && session.Lineage == lineage })
	if index < 0 {
		return CrewSession{}
	}
	return situation.Sessions[index]
}

func (situation CrewSituation) isHelper(member CrewMember) bool {
	return member.Party == PlanPartyOwnerAgents && situation.baseSeat(member) != ""
}

func (situation CrewSituation) baseSeat(member CrewMember) SeatKey {
	switch member.Party {
	case PlanPartySeat:
		return member.Seat
	case PlanPartyOwnerAgents:
		return situation.session(member.Lineage).Under
	case PlanPartyOwner, PlanPartyOutside:
	}
	return ""
}

func (situation CrewSituation) heldBy(seat SeatKey) int {
	held := 0
	for _, session := range situation.Sessions {
		if session.Seat == seat {
			held++
		}
	}
	return held
}

func (situation CrewSituation) arrivedIn(seat SeatKey) int {
	arrived := 0
	for _, session := range situation.Sessions {
		if session.Seat == seat && session.Lineage != 0 {
			arrived++
		}
	}
	return arrived
}

func (situation CrewSituation) HasFreePlace(seat, countsFor SeatKey) bool {
	if seat == "" {
		if _, planned := situation.Plan.seat(countsFor); !planned {
			return false
		}
		_, reached := situation.sessionsUnderLimit(CrewMember{}, append([]SeatKey{countsFor}, situation.Plan.seatsAbove(countsFor)...))
		return !reached
	}
	planned, known := situation.Plan.seat(seat)
	if !known || !planned.HeldBy.HasRoom(situation.heldBy(seat)) {
		return false
	}
	_, reached := situation.sessionsUnderLimit(CrewMember{}, situation.Plan.seatsAbove(seat))
	return !reached
}

func (situation CrewSituation) sessionsUnder(seat SeatKey) int {
	under := 0
	for _, session := range situation.Sessions {
		if (session.Seat != "" && situation.Plan.isAbove(seat, session.Seat)) ||
			(session.Seat == "" && (session.Under == seat || situation.Plan.isAbove(seat, session.Under))) {
			under++
		}
	}
	return under
}

func (situation CrewSituation) openedBy(seat SeatKey, template PlanThreadKey) int {
	opened := 0
	for _, thread := range situation.Threads {
		if thread.OpenedBy == seat && !thread.isStanding() && (template == "" || thread.Key == template) {
			opened++
		}
	}
	return opened
}

func (situation CrewSituation) pausingSeats() []SeatKey {
	var seats []SeatKey
	for _, absence := range situation.Absences {
		if !absence.PauseLifted {
			seats = append(seats, absence.Seat)
		}
	}
	return seats
}

func (situation CrewSituation) IsPaused() bool {
	return situation.PausedManually || len(situation.pausingSeats()) > 0
}

func (situation CrewSituation) lacks(seat SeatKey) bool {
	return slices.ContainsFunc(situation.Absences, func(absence CrewAbsence) bool {
		return absence.Seat == seat && !absence.PauseLifted
	})
}

func (situation CrewSituation) classify(member CrewMember) CrewMember {
	isOfOwner := member.Party == PlanPartyOwner || member.Party == PlanPartyOwnerAgents
	if isOfOwner && (situation.Owner == 0 || member.Account != situation.Owner) {
		member.Party = PlanPartyOutside
	}
	return member
}

func (situation CrewSituation) classifyThread(thread CrewThread) CrewThread {
	present := make([]CrewMember, 0, len(thread.Present))
	for _, member := range thread.Present {
		present = append(present, situation.classify(member))
	}
	answers := make([]CrewAnswer, 0, len(thread.Answers))
	for _, answer := range thread.Answers {
		answers = append(answers, CrewAnswer{
			Asked: situation.classify(answer.Asked), By: situation.classify(answer.By), IsAutomatic: answer.IsAutomatic,
		})
	}
	thread.Present, thread.Answers = present, answers
	return thread
}

func (situation CrewSituation) classifyAll(gesture StructureGesture) (CrewSituation, StructureGesture) {
	threads := make([]CrewThread, 0, len(situation.Threads))
	for _, thread := range situation.Threads {
		threads = append(threads, situation.classifyThread(thread))
	}
	named := make([]CrewMember, 0, len(gesture.Named))
	for _, member := range gesture.Named {
		named = append(named, situation.classify(member))
	}
	gesture.By, gesture.Target = situation.classify(gesture.By), situation.classify(gesture.Target)
	gesture.Thread, gesture.Named = situation.classifyThread(gesture.Thread), named
	situation.Threads = threads
	return situation, gesture
}
