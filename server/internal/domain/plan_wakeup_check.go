package domain

import (
	"fmt"
	"slices"
	"strings"
)

func reviewPlanWakeup(problems *planProblems, thread PlanThread, wakeup PlanWakeup, standing bool, seats map[SeatKey]Seat) {
	refusalFor := func(code PlanProblemCode, why, whatToDo string) *Refusal {
		return threadRefusal(code, thread.Key, PlanThreadConstraintWakeups, why, whatToDo)
	}
	weekly := len(wakeup.Days) > 0 || wakeup.At != ""
	forms := 0
	for _, used := range []bool{wakeup.After != 0, wakeup.Every != 0, weekly} {
		if used {
			forms++
		}
	}
	if forms != 1 {
		problems.add(refusalFor(PlanProblemWakeupMoment, fmt.Sprintf("A wake-up of thread %q does not say when in one way.", thread.Key),
			"Give one of: after, every, or days with at."), forms > 1)
	}
	if standing && wakeup.After != 0 {
		problems.addUnfinished(refusalFor(PlanProblemWakeupAfterInStanding, fmt.Sprintf("A wake-up of the standing thread %q counts from an opening it does not have.", thread.Key),
			"In a standing thread, use every, or days with at."))
	}
	if !standing && weekly {
		problems.addUnfinished(refusalFor(PlanProblemWakeupDaysInTemplate, fmt.Sprintf("A wake-up of the template %q is set on days of the week.", thread.Key),
			"In a template, use after or every, counted from the opening."))
	}
	if (wakeup.After != 0 && !wakeup.After.Valid()) || (wakeup.Every != 0 && !wakeup.Every.Valid()) {
		problems.addWrong(refusalFor(PlanProblemWakeupDelay, fmt.Sprintf("A wake-up of thread %q has a delay that is not valid.", thread.Key),
			"Give a duration in whole minutes."))
	}
	written := arePlanWeekdays(wakeup.Days) && (wakeup.At == "" || isPlanClock(wakeup.At))
	if weekly && (!written || len(wakeup.Days) == 0 || wakeup.At == "") {
		problems.add(refusalFor(PlanProblemWakeupDays, fmt.Sprintf("A wake-up of thread %q has days or a time that are not valid.", thread.Key),
			fmt.Sprintf("Give days among %q, each once, and a time as HH:MM.", AllPlanWeekdays())), !written)
	}
	reviewWakeupSeats(problems, thread, wakeup, seats)
	if body, refusal := ValidateWakeupBody(wakeup.Text); refusal != nil || body != wakeup.Text {
		problems.add(refusalFor(PlanProblemWakeupText, fmt.Sprintf("A wake-up of thread %q has a text that is empty, too long or padded.", thread.Key),
			"Give a short text without leading or trailing spaces."), strings.TrimSpace(wakeup.Text) != "")
	}
}

func reviewWakeupSeats(problems *planProblems, thread PlanThread, wakeup PlanWakeup, seats map[SeatKey]Seat) {
	if len(wakeup.Seats) == 0 {
		problems.addUnfinished(threadRefusal(PlanProblemWakeupNoSeat, thread.Key, PlanThreadConstraintWakeups, fmt.Sprintf("A wake-up of thread %q wakes no seat.", thread.Key), "Name the seats it wakes."))
	}
	for index, seat := range wakeup.Seats {
		_, known := seats[seat]
		repeated := slices.Contains(wakeup.Seats[:index], seat)
		if repeated || !thread.hasPresent(PlanParticipant{Party: PlanPartySeat, Seat: seat}) {
			code := PlanProblemWakeupSeatAbsent
			if repeated {
				code = PlanProblemWakeupSeatRepeated
			}
			problems.add(threadRefusal(code, thread.Key, PlanThreadConstraintWakeups, fmt.Sprintf("A wake-up of thread %q names %q wrongly.", thread.Key, seat),
				"Name seats that are present in the thread from the start, each once.").alsoNamingSeats(seat), repeated || !known)
		}
	}
}

func arePlanWeekdays(days []PlanWeekday) bool {
	for index, day := range days {
		if !day.Valid() || slices.Contains(days[:index], day) {
			return false
		}
	}
	return true
}

func isPlanClock(clock string) bool {
	hour, minute, ok := parseClockHHMM(clock)
	return ok && clock == fmt.Sprintf("%02d:%02d", hour, minute)
}
