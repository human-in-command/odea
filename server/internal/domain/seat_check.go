package domain

import (
	"fmt"
	"slices"
	"unicode/utf8"
)

func validateSeat(seat Seat, templates map[PlanThreadKey]bool) *Refusal {
	switch {
	case !isPlanKey(string(seat.Key)):
		return seatRefusal(seat.Key, SeatConstraintPlace, fmt.Sprintf("The seat key %q is not valid.", seat.Key), planKeyAdvice)
	case !isFilledLine(seat.Name, SeatNameMax):
		return planRefusal("seat", string(seat.Key), "name",
			fmt.Sprintf("The name of seat %q is empty, too long or on several lines.", seat.Key),
			"Give the seat a name on one line, 100 characters at most.")
	case utf8.RuneCountInString(seat.Brief) > SeatBriefMax:
		return seatRefusal(seat.Key, SeatConstraintBrief, fmt.Sprintf("The brief of seat %q is too long.", seat.Key),
			"Keep it to 1500 characters at most.")
	case !seat.HeldBy.Valid() || (!seat.HeldBy.Unlimited && seat.HeldBy.AtMost < 1):
		return seatRefusal(seat.Key, SeatConstraintHeldBy,
			fmt.Sprintf("Seat %q does not say how many sessions may hold it.", seat.Key),
			`Give a number of at least 1, or "unlimited".`)
	case seat.ReinforceAt != nil && (*seat.ReinforceAt < 1 || !seat.HeldBy.AllowsSeveral()):
		return seatRefusal(seat.Key, SeatConstraintReinforcement,
			fmt.Sprintf("Seat %q cannot have this reinforcement threshold.", seat.Key),
			"Set a threshold of at least 1 on a seat that more than one session may hold, or remove it.")
	case seat.SessionsUnder != nil && *seat.SessionsUnder < 0:
		return seatRefusal(seat.Key, SeatConstraintSessionsUnder,
			fmt.Sprintf("The total of sessions under seat %q is below 0.", seat.Key),
			"Give 0 for never, a higher total, or remove it.")
	case !seat.AnswerWithin.Valid():
		return seatRefusal(seat.Key, SeatConstraintAnswerWithin,
			fmt.Sprintf("Seat %q has no valid delay to answer.", seat.Key), "Give a duration in whole minutes.")
	case !seat.SessionsEnd.Valid():
		return seatRefusal(seat.Key, SeatConstraintSessionsEnd,
			fmt.Sprintf("Seat %q does not say when its sessions end.", seat.Key),
			fmt.Sprintf("Use one of %q.", AllSeatSessionEnds()))
	}
	if refusal := validateSeatLevels(seat.Key, seat.Levels); refusal != nil {
		return refusal
	}
	return validateSeatThreadOpening(seat.Key, seat.OpensThreads, templates)
}

func validateSeatLevels(key SeatKey, levels SeatLevels) *Refusal {
	ordered := AllCognitiveLevels()
	highest := slices.Index(ordered, levels.Highest)
	lowest := slices.Index(ordered, levels.Lowest)
	if highest < 0 || (levels.Lowest != "" && (lowest < 0 || lowest > highest)) {
		return seatRefusal(key, SeatConstraintLevels, fmt.Sprintf("The levels of seat %q are not valid.", key),
			fmt.Sprintf("Give a highest level among %q, and a lowest one, if any, that is not above it.", ordered))
	}
	return nil
}

func validateSeatThreadOpening(key SeatKey, opening *SeatThreadOpening, templates map[PlanThreadKey]bool) *Refusal {
	if opening == nil {
		return nil
	}
	refuse := func(why, whatToDo string) *Refusal {
		return seatRefusal(key, SeatConstraintOpensThreads, why, whatToDo)
	}
	if opening.Total == nil || !opening.Total.Valid() {
		return refuse(fmt.Sprintf("Seat %q opens threads without a total.", key), `Give 0 for never, a number, or "unlimited".`)
	}
	listed := map[PlanThreadKey]bool{}
	for _, entry := range opening.Templates {
		switch {
		case !templates[entry.Template]:
			return refuse(fmt.Sprintf("Seat %q names the template %q, which the plan does not have.", key, entry.Template),
				"Name a template of the plan.")
		case listed[entry.Template]:
			return refuse(fmt.Sprintf("Seat %q lists the template %q twice.", key, entry.Template), "List each template once.")
		case entry.AtMost != nil && *entry.AtMost < 1:
			return refuse(fmt.Sprintf("Seat %q gives no valid number for the template %q.", key, entry.Template),
				"Give a number of at least 1, or remove it.")
		}
		listed[entry.Template] = true
	}
	for index, requester := range opening.OnRequestOf {
		if !requester.Valid() || slices.Contains(opening.OnRequestOf[:index], requester) {
			return refuse(fmt.Sprintf("Seat %q lists %q wrongly among those who may ask for a thread.", key, requester),
				fmt.Sprintf("List each of %q once at most.", AllSeatThreadRequesters()))
		}
	}
	return nil
}

func seatRefusal(key SeatKey, constraint SeatConstraint, why, whatToDo string) *Refusal {
	return planRefusal("seat", string(key), string(constraint), why, whatToDo)
}
