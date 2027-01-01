package domain

import (
	"fmt"
	"slices"
	"unicode/utf8"
)

func reviewSeat(problems *planProblems, seat Seat, templates map[PlanThreadKey]bool) {
	if !isPlanKey(string(seat.Key)) {
		problems.addWrong(seatRefusal(PlanProblemSeatKey, seat.Key, SeatConstraintPlace, fmt.Sprintf("The seat key %q is not valid.", seat.Key), planKeyAdvice))
	}
	if !isFilledLine(seat.Name, SeatNameMax) {
		problems.add(planRefusal(PlanProblemSeatName, "seat", string(seat.Key), "name",
			fmt.Sprintf("The name of seat %q is empty, too long or on several lines.", seat.Key),
			"Give the seat a name on one line, 100 characters at most."), !isLineWithin(seat.Name, SeatNameMax))
	}
	if utf8.RuneCountInString(seat.Brief) > SeatBriefMax {
		problems.addWrong(seatRefusal(PlanProblemSeatBriefTooLong, seat.Key, SeatConstraintBrief, fmt.Sprintf("The brief of seat %q is too long.", seat.Key),
			"Keep it to 1500 characters at most."))
	}
	if !seat.HeldBy.Valid() || seat.HeldBy == (PlanCount{}) {
		problems.add(seatRefusal(PlanProblemSeatHeldBy, seat.Key, SeatConstraintHeldBy,
			fmt.Sprintf("Seat %q does not say how many sessions may hold it.", seat.Key),
			`Give a number of at least 1, or "unlimited".`), !seat.HeldBy.Valid())
	}
	if seat.ReinforceAt != nil && (*seat.ReinforceAt < 1 || !seat.HeldBy.AllowsSeveral()) {
		problems.add(seatRefusal(PlanProblemSeatReinforceAt, seat.Key, SeatConstraintReinforcement,
			fmt.Sprintf("Seat %q cannot have this reinforcement threshold.", seat.Key),
			"Set a threshold of at least 1 on a seat that more than one session may hold, or remove it."), *seat.ReinforceAt < 1)
	}
	if seat.SessionsUnder != nil && *seat.SessionsUnder < 0 {
		problems.addWrong(seatRefusal(PlanProblemSeatSessionsUnder, seat.Key, SeatConstraintSessionsUnder,
			fmt.Sprintf("The total of sessions under seat %q is below 0.", seat.Key),
			"Give 0 for never, a higher total, or remove it."))
	}
	if !seat.AnswerWithin.Valid() {
		problems.add(seatRefusal(PlanProblemSeatAnswerWithin, seat.Key, SeatConstraintAnswerWithin,
			fmt.Sprintf("Seat %q has no valid delay to answer.", seat.Key), "Give a duration in whole minutes."), seat.AnswerWithin != 0)
	}
	if !seat.SessionsEnd.Valid() {
		problems.add(seatRefusal(PlanProblemSeatSessionsEnd, seat.Key, SeatConstraintSessionsEnd,
			fmt.Sprintf("Seat %q does not say when its sessions end.", seat.Key),
			fmt.Sprintf("Use one of %q.", AllSeatSessionEnds())), seat.SessionsEnd != "")
	}
	reviewSeatLevels(problems, seat.Key, seat.Levels)
	reviewSeatThreadOpening(problems, seat.Key, seat.OpensThreads, templates)
}

func reviewSeatLevels(problems *planProblems, key SeatKey, levels SeatLevels) {
	ordered := AllCognitiveLevels()
	highest := slices.Index(ordered, levels.Highest)
	lowest := slices.Index(ordered, levels.Lowest)
	if highest >= 0 && (levels.Lowest == "" || (lowest >= 0 && lowest <= highest)) {
		return
	}
	unknown := (levels.Highest != "" && highest < 0) || (levels.Lowest != "" && lowest < 0)
	problems.add(seatRefusal(PlanProblemSeatLevels, key, SeatConstraintLevels, fmt.Sprintf("The levels of seat %q are not valid.", key),
		fmt.Sprintf("Give a highest level among %q, and a lowest one, if any, that is not above it.", ordered)), unknown)
}

func reviewSeatThreadOpening(problems *planProblems, key SeatKey, opening *SeatThreadOpening, templates map[PlanThreadKey]bool) {
	if opening == nil {
		return
	}
	refusalFor := func(code PlanProblemCode, why, whatToDo string) *Refusal {
		return seatRefusal(code, key, SeatConstraintOpensThreads, why, whatToDo)
	}
	if opening.Total == nil || !opening.Total.Valid() {
		problems.add(refusalFor(PlanProblemOpeningTotal, fmt.Sprintf("Seat %q opens threads without a total.", key), `Give 0 for never, a number, or "unlimited".`),
			opening.Total != nil)
	}
	listed := map[PlanThreadKey]bool{}
	for _, entry := range opening.Templates {
		switch {
		case !templates[entry.Template]:
			problems.addWrong(refusalFor(PlanProblemOpeningTemplateUnknown, fmt.Sprintf("Seat %q names the template %q, which the plan does not have.", key, entry.Template),
				"Name a template of the plan.").alsoNamingThreads(entry.Template))
		case listed[entry.Template]:
			problems.addWrong(refusalFor(PlanProblemOpeningTemplateRepeated, fmt.Sprintf("Seat %q lists the template %q twice.", key, entry.Template), "List each template once.").alsoNamingThreads(entry.Template))
		case entry.AtMost != nil && *entry.AtMost < 1:
			problems.addWrong(refusalFor(PlanProblemOpeningTemplateNumber, fmt.Sprintf("Seat %q gives no valid number for the template %q.", key, entry.Template),
				"Give a number of at least 1, or remove it.").alsoNamingThreads(entry.Template))
		}
		listed[entry.Template] = true
	}
	for index, requester := range opening.OnRequestOf {
		if !requester.Valid() || slices.Contains(opening.OnRequestOf[:index], requester) {
			problems.addWrong(refusalFor(PlanProblemRequesterList, fmt.Sprintf("Seat %q lists %q wrongly among those who may ask for a thread.", key, requester),
				fmt.Sprintf("List each of %q once at most.", AllSeatThreadRequesters())))
		}
	}
}

func seatRefusal(code PlanProblemCode, key SeatKey, constraint SeatConstraint, why, whatToDo string) *Refusal {
	return planRefusal(code, "seat", string(key), string(constraint), why, whatToDo)
}
