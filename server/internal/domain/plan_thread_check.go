package domain

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"odea/shared/apiv3"
)

func validatePlanThreads(plan StructurePlan, seats map[SeatKey]Seat) *Refusal {
	taken := map[PlanThreadKey]bool{}
	check := func(thread PlanThread, standing bool) *Refusal {
		if !isPlanKey(string(thread.Key)) {
			return planRefusal("thread", string(thread.Key), "key",
				fmt.Sprintf("The thread key %q is not valid.", thread.Key), planKeyAdvice)
		}
		if taken[thread.Key] {
			return planRefusal("thread", string(thread.Key), "key", fmt.Sprintf("Two threads have the key %q.", thread.Key),
				"Give each standing thread and template its own key.")
		}
		taken[thread.Key] = true
		return validatePlanThread(thread, standing, seats)
	}
	for _, thread := range plan.Threads {
		if refusal := check(thread, true); refusal != nil {
			return refusal
		}
	}
	for _, template := range plan.Templates {
		if refusal := check(template, false); refusal != nil {
			return refusal
		}
	}
	return nil
}

func validatePlanThread(thread PlanThread, standing bool, seats map[SeatKey]Seat) *Refusal {
	if !isFilledLine(thread.Name, apiv3.SubjectMaxLen) {
		return planRefusal("thread", string(thread.Key), "name",
			fmt.Sprintf("The name of thread %q is empty, too long or on several lines.", thread.Key),
			"Give the thread a name on one line, 200 characters at most.")
	}
	if (standing && strings.TrimSpace(thread.Goal) == "") || utf8.RuneCountInString(thread.Goal) > apiv3.GoalMaxLen {
		return threadRefusal(thread.Key, PlanThreadConstraintGoal,
			fmt.Sprintf("The goal of thread %q is missing or too long.", thread.Key),
			"Give a standing thread a goal, 600 characters at most. A template may leave it to whoever opens it.")
	}
	if refusal := validatePlanParticipants(thread, standing, seats); refusal != nil {
		return refusal
	}
	for _, wakeup := range thread.Wakeups {
		if refusal := validatePlanWakeup(thread, wakeup, standing); refusal != nil {
			return refusal
		}
	}
	for index, document := range thread.Documents {
		if !isPlanKey(string(document)) || slices.Contains(thread.Documents[:index], document) {
			return threadRefusal(thread.Key, PlanThreadConstraintDocuments,
				fmt.Sprintf("Thread %q names the pinned document %q wrongly.", thread.Key, document),
				"Name each pinned document once, by a key. "+planKeyAdvice)
		}
	}
	return validatePlanThreadEnd(thread, standing)
}

func validatePlanParticipants(thread PlanThread, standing bool, seats map[SeatKey]Seat) *Refusal {
	refuse := func(why, whatToDo string) *Refusal {
		return threadRefusal(thread.Key, PlanThreadConstraintParticipants, why, whatToDo)
	}
	seen := map[PlanParticipant]bool{}
	outside := false
	for _, participant := range thread.Participants {
		_, known := seats[participant.Seat]
		switch {
		case !participant.Party.Valid() || !participant.Entry.Valid():
			return refuse(fmt.Sprintf("Thread %q has a participant of an unknown kind.", thread.Key),
				fmt.Sprintf("Use a party among %q and an entry among %q.", AllPlanParties(), AllPlanParticipantEntries()))
		case participant.Party == PlanPartySeat && !known:
			return refuse(fmt.Sprintf("Thread %q names the seat %q, which the plan does not have.", thread.Key, participant.Seat),
				"Name a seat of the plan.")
		case participant.Party != PlanPartySeat && participant.Seat != "":
			return refuse(fmt.Sprintf("Thread %q names a seat for a participant that is not a seat.", thread.Key),
				"Name a seat only when the party is a seat.")
		}
		identity := PlanParticipant{Party: participant.Party, Seat: participant.Seat}
		if seen[identity] {
			return refuse(fmt.Sprintf("Thread %q lists a participant twice.", thread.Key), "List each participant once.")
		}
		seen[identity] = true
		outside = outside || participant.Party == PlanPartyOutside
	}
	if standing && outside && thread.hasPresent(PlanParticipant{Party: PlanPartyOwner}) {
		return refuse(fmt.Sprintf("Thread %q is a thread of the owner, and lets the outside in.", thread.Key),
			"Remove the outside from it, and let the outside reach a seat in another thread.")
	}
	return nil
}

func validatePlanThreadEnd(thread PlanThread, standing bool) *Refusal {
	refuse := func(why, whatToDo string) *Refusal {
		return threadRefusal(thread.Key, PlanThreadConstraintEnd, why, whatToDo)
	}
	end := thread.End
	switch {
	case !end.Kind.Valid():
		return refuse(fmt.Sprintf("Thread %q does not say when it ends.", thread.Key),
			fmt.Sprintf("Use one of %q.", AllPlanThreadEndKinds()))
	case standing != (end.Kind == PlanThreadEndsNever):
		return refuse(fmt.Sprintf("Thread %q cannot end this way.", thread.Key),
			"A standing thread never ends; a thread opened from a template does.")
	case (end.Kind == PlanThreadEndsAfterAnswer) != (len(end.Seats) > 0 || end.Owner):
		return refuse(fmt.Sprintf("Thread %q names those whose answer it waits for wrongly.", thread.Key),
			"Name at least one seat or the owner for an end after an answer, and none otherwise.")
	case end.Owner && !thread.hasParty(PlanPartyOwner):
		return refuse(fmt.Sprintf("Thread %q waits for an answer from the owner, who does not take part in it.", thread.Key),
			"Add the owner to its participants.")
	}
	for index, seat := range end.Seats {
		if !thread.hasSeat(seat) || slices.Contains(end.Seats[:index], seat) {
			return refuse(fmt.Sprintf("Thread %q waits for an answer from %q wrongly.", thread.Key, seat),
				"Name seats that take part in the thread, each once.")
		}
	}
	return nil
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

func threadRefusal(key PlanThreadKey, constraint PlanThreadConstraint, why, whatToDo string) *Refusal {
	return planRefusal("thread", string(key), string(constraint), why, whatToDo)
}
