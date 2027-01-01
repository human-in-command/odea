package domain

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"odea/shared/apiv3"
)

func reviewPlanThreads(problems *planProblems, plan StructurePlan, seats map[SeatKey]Seat) {
	taken := map[PlanThreadKey]bool{}
	review := func(thread PlanThread, standing bool) {
		if !isPlanKey(string(thread.Key)) {
			problems.addWrong(planRefusal(PlanProblemThreadKey, "thread", string(thread.Key), "key",
				fmt.Sprintf("The thread key %q is not valid.", thread.Key), planKeyAdvice))
		}
		if taken[thread.Key] {
			problems.addWrong(planRefusal(PlanProblemThreadKeyTaken, "thread", string(thread.Key), "key", fmt.Sprintf("Two threads have the key %q.", thread.Key),
				"Give each standing thread and template its own key."))
		}
		taken[thread.Key] = true
		reviewPlanThread(problems, thread, standing, seats)
	}
	for _, thread := range plan.Threads {
		review(thread, true)
	}
	for _, template := range plan.Templates {
		review(template, false)
	}
}

func reviewPlanThread(problems *planProblems, thread PlanThread, standing bool, seats map[SeatKey]Seat) {
	if !isFilledLine(thread.Name, apiv3.SubjectMaxLen) {
		problems.add(planRefusal(PlanProblemThreadName, "thread", string(thread.Key), "name",
			fmt.Sprintf("The name of thread %q is empty, too long or on several lines.", thread.Key),
			"Give the thread a name on one line, 200 characters at most."), !isLineWithin(thread.Name, apiv3.SubjectMaxLen))
	}
	tooLong := utf8.RuneCountInString(thread.Goal) > apiv3.GoalMaxLen
	if tooLong || (standing && strings.TrimSpace(thread.Goal) == "") {
		problems.add(threadRefusal(PlanProblemThreadGoal, thread.Key, PlanThreadConstraintGoal,
			fmt.Sprintf("The goal of thread %q is missing or too long.", thread.Key),
			"Give a standing thread a goal, 600 characters at most. A template may leave it to whoever opens it."), tooLong)
	}
	reviewPlanParticipants(problems, thread, standing, seats)
	for _, wakeup := range thread.Wakeups {
		reviewPlanWakeup(problems, thread, wakeup, standing, seats)
	}
	for index, document := range thread.Documents {
		if !isPlanKey(string(document)) || slices.Contains(thread.Documents[:index], document) {
			problems.addWrong(threadRefusal(PlanProblemThreadDocument, thread.Key, PlanThreadConstraintDocuments,
				fmt.Sprintf("Thread %q names the pinned document %q wrongly.", thread.Key, document),
				"Name each pinned document once, by a key. "+planKeyAdvice))
		}
	}
	reviewPlanThreadEnd(problems, thread, standing, seats)
}

func reviewPlanParticipants(problems *planProblems, thread PlanThread, standing bool, seats map[SeatKey]Seat) {
	refusalFor := func(code PlanProblemCode, why, whatToDo string) *Refusal {
		return threadRefusal(code, thread.Key, PlanThreadConstraintParticipants, why, whatToDo)
	}
	seen := map[PlanParticipant]bool{}
	outside := false
	for _, participant := range thread.Participants {
		_, known := seats[participant.Seat]
		if !participant.Party.Valid() || !participant.Entry.Valid() {
			unknown := (participant.Party != "" && !participant.Party.Valid()) || (participant.Entry != "" && !participant.Entry.Valid())
			problems.add(refusalFor(PlanProblemParticipantKind, fmt.Sprintf("Thread %q has a participant of an unknown kind.", thread.Key),
				fmt.Sprintf("Use a party among %q and an entry among %q.", AllPlanParties(), AllPlanParticipantEntries())), unknown)
		}
		if participant.Party == PlanPartySeat && !known {
			problems.add(refusalFor(PlanProblemParticipantSeatUnknown, fmt.Sprintf("Thread %q names the seat %q, which the plan does not have.", thread.Key, participant.Seat),
				"Name a seat of the plan.").alsoNamingSeats(participant.Seat), participant.Seat != "")
		}
		if participant.Party != PlanPartySeat && participant.Seat != "" {
			problems.add(refusalFor(PlanProblemParticipantSeatNeedless, fmt.Sprintf("Thread %q names a seat for a participant that is not a seat.", thread.Key),
				"Name a seat only when the party is a seat."), participant.Party != "" || !known)
		}
		identity := PlanParticipant{Party: participant.Party, Seat: participant.Seat}
		if seen[identity] {
			problems.add(refusalFor(PlanProblemParticipantRepeated, fmt.Sprintf("Thread %q lists a participant twice.", thread.Key), "List each participant once."),
				participant.Party != "" && (participant.Party != PlanPartySeat || participant.Seat != ""))
		}
		seen[identity] = true
		outside = outside || participant.Party == PlanPartyOutside
	}
	if standing && outside && thread.hasPresent(PlanParticipant{Party: PlanPartyOwner}) {
		problems.addUnfinished(refusalFor(PlanProblemOwnerThreadOutside, fmt.Sprintf("Thread %q is a thread of the owner, and lets the outside in.", thread.Key),
			"Remove the outside from it, and let the outside reach a seat in another thread."))
	}
}

func reviewPlanThreadEnd(problems *planProblems, thread PlanThread, standing bool, seats map[SeatKey]Seat) {
	refusalFor := func(code PlanProblemCode, why, whatToDo string) *Refusal {
		return threadRefusal(code, thread.Key, PlanThreadConstraintEnd, why, whatToDo)
	}
	end := thread.End
	if !end.Kind.Valid() {
		problems.add(refusalFor(PlanProblemEndMissing, fmt.Sprintf("Thread %q does not say when it ends.", thread.Key),
			fmt.Sprintf("Use one of %q.", AllPlanThreadEndKinds())), end.Kind != "")
	}
	if standing != (end.Kind == PlanThreadEndsNever) {
		problems.addUnfinished(refusalFor(PlanProblemEndUnfit, fmt.Sprintf("Thread %q cannot end this way.", thread.Key),
			"A standing thread never ends; a thread opened from a template does."))
	}
	if (end.Kind == PlanThreadEndsAfterAnswer) != (len(end.Seats) > 0 || end.Owner) {
		problems.addUnfinished(refusalFor(PlanProblemEndAnswerers, fmt.Sprintf("Thread %q names those whose answer it waits for wrongly.", thread.Key),
			"Name at least one seat or the owner for an end after an answer, and none otherwise."))
	}
	if end.Owner && !thread.hasParty(PlanPartyOwner) {
		problems.addUnfinished(refusalFor(PlanProblemEndOwnerAbsent, fmt.Sprintf("Thread %q waits for an answer from the owner, who does not take part in it.", thread.Key),
			"Add the owner to its participants."))
	}
	for index, seat := range end.Seats {
		_, known := seats[seat]
		repeated := slices.Contains(end.Seats[:index], seat)
		if repeated || !thread.hasSeat(seat) {
			code := PlanProblemEndSeatAbsent
			if repeated {
				code = PlanProblemEndSeatRepeated
			}
			problems.add(refusalFor(code, fmt.Sprintf("Thread %q waits for an answer from %q wrongly.", thread.Key, seat),
				"Name seats that take part in the thread, each once.").alsoNamingSeats(seat), repeated || !known)
		}
	}
}

func (thread PlanThread) hasParty(party PlanParty) bool {
	return slices.ContainsFunc(thread.Participants, func(participant PlanParticipant) bool {
		return participant.Party == party
	})
}

func (thread PlanThread) hasSeat(seat SeatKey) bool {
	return slices.ContainsFunc(thread.Participants, func(participant PlanParticipant) bool {
		return participant.Party == PlanPartySeat && participant.Seat == seat
	})
}

func (thread PlanThread) hasPresent(wanted PlanParticipant) bool {
	return slices.ContainsFunc(thread.Participants, func(participant PlanParticipant) bool {
		return participant.Party == wanted.Party && participant.Seat == wanted.Seat &&
			participant.Entry == PlanParticipantPresent
	})
}

func threadRefusal(code PlanProblemCode, key PlanThreadKey, constraint PlanThreadConstraint, why, whatToDo string) *Refusal {
	return planRefusal(code, "thread", string(key), string(constraint), why, whatToDo)
}
