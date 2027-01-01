package domain

import (
	"fmt"
	"maps"
	"slices"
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
		never := !seat.OpensThreads.Total.Unlimited && seat.OpensThreads.Total.AtMost == 0
		for _, entry := range seat.OpensThreads.Templates {
			if never {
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
				return threadRefusal(template.Key, PlanThreadConstraintEnd,
					fmt.Sprintf("Seat %q may open template %q, which waits for the answer of no one else.", opener, template.Key),
					"Also wait for another seat or for the owner, or stop that seat from opening it.")
			}
		}
	}
	return nil
}

func validateRequesterTemplates(seat Seat, templates map[PlanThreadKey]PlanThread) *Refusal {
	for _, requester := range seat.OpensThreads.OnRequestOf {
		party := requester.party()
		counting := 0
		for _, entry := range seat.OpensThreads.Templates {
			if templates[entry.Template].hasParty(party) {
				counting++
			}
		}
		if counting != 1 {
			return seatRefusal(seat.Key, SeatConstraintOpensThreads,
				fmt.Sprintf("Seat %q opens threads for %q, and %d of its templates count it among their participants.",
					seat.Key, requester, counting),
				"List exactly one template in which that requester takes part.")
		}
	}
	return nil
}
