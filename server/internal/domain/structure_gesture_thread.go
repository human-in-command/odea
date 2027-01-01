package domain

import (
	"fmt"
	"slices"
	"strings"
)

func (situation CrewSituation) takesPart(member CrewMember, thread CrewThread) bool {
	return thread.reaches(member) || situation.Plan.threadOf(thread).lists(member)
}

func (situation CrewSituation) threadSeats(thread CrewThread) []SeatKey {
	if thread.isStanding() {
		return situation.Plan.threadOf(thread).presentSeats()
	}
	return []SeatKey{thread.OpenedBy}
}

func judgeEnterThread(situation CrewSituation, gesture StructureGesture) StructureAnswer {
	thread, entering := gesture.Thread, gesture.subject()
	isSecond := !thread.isStanding() && thread.hasColleagueOf(entering)
	switch {
	case thread.has(entering), situation.Plan.threadOf(thread).lists(entering) && !isSecond:
		return allowGesture(StructureReasonForeseen)
	case entering.Party == PlanPartyOutside, gesture.By.Party == PlanPartyOutside:
		return situation.refuseOutside(gesture.By, onThread(PlanThreadConstraintParticipants), "No one from outside enters this thread, or invites someone who is not expected.")
	}
	why := fmt.Sprintf("The plan does not foresee %s in this thread.", entering.describe())
	if isSecond {
		why = fmt.Sprintf("One session of %s is already in this thread, and the plan does not foresee another.", entering.describe())
	}
	return situation.needAgreement(gesture.By, onThread(PlanThreadConstraintParticipants), agreementScope{
		strictlyAbove: []SeatKey{situation.baseSeat(entering)},
		atOrAbove:     situation.threadSeats(thread),
		owner:         entering.Party == PlanPartyOwner || situation.isOwnerThread(thread),
	}, why)
}

func judgeLeaveThread(situation CrewSituation, gesture StructureGesture) StructureAnswer {
	thread, leaving := gesture.Thread, gesture.subject()
	isKept := situation.Plan.threadOf(thread).hasPresent(PlanParticipant{Party: leaving.Party, Seat: leaving.Seat}) &&
		(thread.isStanding() || leaving.Lineage == 0 || !thread.hasColleagueOf(leaving))
	isSelf := leaving.isSame(gesture.By)
	switch {
	case isSelf && leaving.Party == PlanPartyOutside:
		return allowGesture(StructureReasonForeseen)
	case gesture.By.Party == PlanPartyOutside:
		return situation.refuseOutside(gesture.By, onThread(PlanThreadConstraintParticipants), "Someone from outside cannot remove anyone.")
	case isKept:
		return situation.refuseFixed(gesture.By, onThread(PlanThreadConstraintParticipants),
			fmt.Sprintf("The plan keeps %s in this thread until it ends.", leaving.describe()))
	case isSelf:
		return allowGesture(StructureReasonForeseen)
	}
	return situation.needAgreement(gesture.By, onThread(PlanThreadConstraintParticipants), agreementScope{
		strictlyAbove: []SeatKey{situation.baseSeat(leaving)},
		atOrAbove:     situation.threadSeats(thread),
		owner:         leaving.Party == PlanPartyOwner || situation.isOwnerThread(thread),
	}, fmt.Sprintf("The plan does not foresee that %s is removed from this thread.", leaving.describe()))
}

func judgeCloseThread(situation CrewSituation, gesture StructureGesture) StructureAnswer {
	thread := gesture.Thread
	switch {
	case gesture.By.Party == PlanPartyOutside:
		return situation.refuseOutside(gesture.By, onThread(PlanThreadConstraintEnd), "Someone from outside cannot close a thread.")
	case thread.isStanding():
		return situation.refuseFixed(gesture.By, onThread(PlanThreadConstraintEnd), "This thread is written in the plan: it stays open as long as the crew works.")
	case thread.End.Kind == PlanThreadEndsAfterAnswer && !thread.isAnswered():
		awaited := strings.Join(thread.End.awaitedBy(thread.OpenedBy), " or ")
		if awaited == "" {
			return situation.refuseFixed(gesture.By, onThread(PlanThreadConstraintEnd), "This thread waits for an answer that no one else can give: only the owner closes it.")
		}
		return refuseGesture(StructureReasonForbidden, onThread(PlanThreadConstraintEnd),
			fmt.Sprintf("This thread ends after an answer from %s, and none was given.", awaited),
			fmt.Sprintf("Make a request to %s in this thread, and close it once it is answered.", awaited))
	case thread.reaches(gesture.By), isSeatMember(gesture.By) && gesture.By.Seat == thread.OpenedBy, situation.inherits(gesture.By, thread):
		return allowGesture(StructureReasonForeseen)
	}
	return situation.needAgreement(gesture.By, onThread(PlanThreadConstraintParticipants), agreementScope{atOrAbove: situation.threadSeats(thread)},
		"The plan does not foresee that someone who takes no part in this thread closes it.")
}

func (situation CrewSituation) inherits(member CrewMember, thread CrewThread) bool {
	_, isPlanned := situation.Plan.seat(thread.OpenedBy)
	return isSeatMember(member) && !isPlanned && slices.Contains(thread.AboveOpener, member.Seat)
}

func (end PlanThreadEnd) awaitedBy(opener SeatKey) []string {
	var names []string
	for _, seat := range end.Seats {
		if seat != opener {
			names = append(names, fmt.Sprintf("seat %q", seat))
		}
	}
	if end.Owner {
		names = append(names, "the owner")
	}
	return names
}

func judgeRenameThread(situation CrewSituation, gesture StructureGesture) StructureAnswer {
	switch {
	case gesture.By.Party == PlanPartyOutside:
		return situation.refuseOutside(gesture.By, onThread(PlanThreadConstraintGoal), "Someone from outside cannot change the name or the goal of a thread.")
	case gesture.Thread.isStanding(), gesture.Thread.Key != "":
		return situation.refuseFixed(gesture.By, onThread(PlanThreadConstraintGoal), "The name and the goal of this thread are fixed once it is open.")
	}
	return situation.needAgreement(gesture.By, onThread(PlanThreadConstraintGoal),
		agreementScope{strictlyAbove: []SeatKey{gesture.Thread.OpenedBy}, owner: gesture.Thread.OpenedBy == ""},
		"The plan says nothing of this thread, so its name and goal change with an agreement.")
}

func judgeWake(situation CrewSituation, gesture StructureGesture) StructureAnswer {
	requester, target := gesture.By, gesture.Target
	isEveryone := target == (CrewMember{})
	isShared := func(thread CrewThread) bool {
		return situation.takesPart(requester, thread) && (isEveryone || situation.takesPart(target, thread))
	}
	isForeseen := isShared(gesture.Thread)
	if !gesture.Thread.isNamed() && !isEveryone {
		isForeseen = slices.ContainsFunc(situation.Threads, isShared)
	}
	switch {
	case gesture.wakesOnlyItself(), isForeseen:
		return allowGesture(StructureReasonForeseen)
	case requester.Party == PlanPartyOutside, target.Party == PlanPartyOutside:
		return situation.refuseOutside(gesture.By, onThread(PlanThreadConstraintParticipants), "This exchange with the outside is not expected.")
	case !isEveryone && situation.baseSeat(requester) == "" && situation.baseSeat(target) == "":
		return allowGesture(StructureReasonNotConcerned)
	}
	scope := agreementScope{strictlyAbove: []SeatKey{situation.baseSeat(target)}}
	if isEveryone {
		scope.atOrAbove = situation.threadSeats(gesture.Thread)
	}
	return situation.needAgreement(requester, onThread(PlanThreadConstraintParticipants), scope, fmt.Sprintf("The plan gives no thread shared with %s.", target.describe()))
}

func judgeQuestionOwner(situation CrewSituation, gesture StructureGesture) StructureAnswer {
	switch {
	case gesture.By.Party == PlanPartyOutside:
		return situation.refuseOutside(gesture.By, onSeat(SeatConstraintQuestionsOwner), "Someone from outside cannot question the owner.")
	case situation.isHelper(gesture.By):
		return situation.needAgreement(gesture.By, onSeat(SeatConstraintQuestionsOwner), agreementScope{},
			"A session without a seat is not foreseen to question the owner.")
	case !isSeatMember(gesture.By):
		return allowGesture(StructureReasonNotConcerned)
	}
	if seat, _ := situation.Plan.seat(gesture.By.Seat); seat.QuestionsOwner {
		return allowGesture(StructureReasonForeseen)
	}
	return situation.refuseFixed(gesture.By, onSeat(SeatConstraintQuestionsOwner), fmt.Sprintf("Seat %q does not question the owner.", gesture.By.Seat))
}
