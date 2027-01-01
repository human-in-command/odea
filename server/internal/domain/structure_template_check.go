package domain

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

func validateTemplateOpeners(plan StructurePlan) *Refusal {
	templates := make(map[PlanThreadKey]PlanThread, len(plan.Templates))
	for _, template := range plan.Templates {
		templates[template.Key] = template
	}
	openers := map[PlanThreadKey]map[SeatKey]bool{}
	for _, seat := range plan.Seats {
		if seat.OpensThreads == nil {
			continue
		}
		for _, entry := range seat.OpensThreads.Templates {
			if seat.OpensThreads.isNever() {
				break
			}
			if openers[entry.Template] == nil {
				openers[entry.Template] = map[SeatKey]bool{}
			}
			openers[entry.Template][seat.Key] = true
		}
		if refusal := validateRequesterTemplates(seat, templates); refusal != nil {
			return refusal
		}
	}
	for _, template := range plan.Templates {
		if template.End.Kind != PlanThreadEndsAfterAnswer || template.End.Owner {
			continue
		}
		for _, opener := range slices.Sorted(maps.Keys(openers[template.Key])) {
			if !slices.ContainsFunc(template.End.Seats, func(seat SeatKey) bool { return seat != opener }) {
				return threadRefusal(PlanProblemEndOnlyOpener, template.Key, PlanThreadConstraintEnd,
					fmt.Sprintf("Seat %q may open template %q, which waits for the answer of no one else.", opener, template.Key),
					"Also wait for another seat or for the owner, or stop that seat from opening it.").alsoNamingSeats(opener)
			}
		}
	}
	return nil
}

func validateRequesterTemplates(seat Seat, templates map[PlanThreadKey]PlanThread) *Refusal {
	for _, requester := range seat.OpensThreads.OnRequestOf {
		party := requester.party()
		var counting []PlanThreadKey
		for _, entry := range seat.OpensThreads.Templates {
			if templates[entry.Template].hasParty(party) {
				counting = append(counting, entry.Template)
			}
		}
		if len(counting) != 1 {
			return requesterTemplatesRefusal(seat.Key, requester, counting)
		}
	}
	return nil
}

func requesterTemplatesRefusal(seat SeatKey, requester SeatThreadRequester, counting []PlanThreadKey) *Refusal {
	asker := "another agent of the owner"
	if requester == SeatThreadForOutside {
		asker = "someone from outside"
	}
	why := fmt.Sprintf("When %s asks seat %q for a thread, Odea must know which template to open. ", asker, seat)
	if len(counting) == 0 {
		return seatRefusal(PlanProblemRequesterWithoutTemplate, seat, SeatConstraintOpensThreads,
			why+"None of the templates this seat may open has them among its participants.",
			"Add them to the participants of one of these templates, or stop this seat from opening threads at their request.")
	}
	quoted := make([]string, 0, len(counting))
	for _, template := range counting {
		quoted = append(quoted, fmt.Sprintf("%q", template))
	}
	return seatRefusal(PlanProblemRequesterSeveralTemplates, seat, SeatConstraintOpensThreads,
		why+fmt.Sprintf("Several have them among their participants: %s.", strings.Join(quoted, ", ")),
		"Keep them in only one of these templates, or leave only one of them in the list of this seat.").alsoNamingThreads(counting...)
}
