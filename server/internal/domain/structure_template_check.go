package domain

import (
	"fmt"
	"maps"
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
		awaited := map[SeatKey]bool{}
		for _, seat := range template.End.Seats {
			awaited[seat] = true
		}
		if maps.Equal(awaited, openers[template.Key]) {
			return threadRefusal(template.Key, PlanThreadConstraintEnd,
				fmt.Sprintf("Template %q waits for an answer only from the seats that may open it.", template.Key),
				"Wait for the answer of another seat as well, or let another seat open it.")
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
