package domain

import (
	"fmt"
	"slices"
)

func validatePlanWakeup(thread PlanThread, wakeup PlanWakeup, standing bool) *Refusal {
	refuse := func(why, whatToDo string) *Refusal {
		return threadRefusal(thread.Key, PlanThreadConstraintWakeups, why, whatToDo)
	}
	weekly := len(wakeup.Days) > 0 || wakeup.At != ""
	forms := 0
	for _, used := range []bool{wakeup.After != 0, wakeup.Every != 0, weekly} {
		if used {
			forms++
		}
	}
	switch {
	case forms != 1:
		return refuse(fmt.Sprintf("A wake-up of thread %q does not say when in one way.", thread.Key),
			"Give one of: after, every, or days with at.")
	case standing && wakeup.After != 0:
		return refuse(fmt.Sprintf("A wake-up of the standing thread %q counts from an opening it does not have.", thread.Key),
			"In a standing thread, use every, or days with at.")
	case !standing && weekly:
		return refuse(fmt.Sprintf("A wake-up of the template %q is set on days of the week.", thread.Key),
			"In a template, use after or every, counted from the opening.")
	case (wakeup.After != 0 && !wakeup.After.Valid()) || (wakeup.Every != 0 && !wakeup.Every.Valid()):
		return refuse(fmt.Sprintf("A wake-up of thread %q has a delay that is not valid.", thread.Key),
			"Give a duration in whole minutes.")
	case weekly && !isPlanWeeklyTime(wakeup.Days, wakeup.At):
		return refuse(fmt.Sprintf("A wake-up of thread %q has days or a time that are not valid.", thread.Key),
			fmt.Sprintf("Give days among %q, each once, and a time as HH:MM.", AllPlanWeekdays()))
	case len(wakeup.Seats) == 0:
		return refuse(fmt.Sprintf("A wake-up of thread %q wakes no seat.", thread.Key), "Name the seats it wakes.")
	}
	for index, seat := range wakeup.Seats {
		present := thread.hasPresent(PlanParticipant{Party: PlanPartySeat, Seat: seat})
		if !present || slices.Contains(wakeup.Seats[:index], seat) {
			return refuse(fmt.Sprintf("A wake-up of thread %q names %q wrongly.", thread.Key, seat),
				"Name seats that are present in the thread from the start, each once.")
		}
	}
	if body, refusal := ValidateWakeupBody(wakeup.Text); refusal != nil || body != wakeup.Text {
		return refuse(fmt.Sprintf("A wake-up of thread %q has a text that is empty, too long or padded.", thread.Key),
			"Give a short text without leading or trailing spaces.")
	}
	return nil
}

func isPlanWeeklyTime(days []PlanWeekday, clock string) bool {
	for index, day := range days {
		if !day.Valid() || slices.Contains(days[:index], day) {
			return false
		}
	}
	hour, minute, ok := parseClockHHMM(clock)
	return len(days) > 0 && ok && clock == fmt.Sprintf("%02d:%02d", hour, minute)
}
