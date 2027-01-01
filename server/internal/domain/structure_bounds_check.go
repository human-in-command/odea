package domain

import "fmt"

const (
	StructureSeatsMax   = 50
	StructureThreadsMax = 100
	PlanParticipantsMax = StructureSeatsMax + 3
	PlanWakeupsMax      = 20
	PlanDocumentsMax    = 20
)

func validatePlanBounds(plan StructurePlan) *Refusal {
	if len(plan.Seats) > StructureSeatsMax {
		return boundRefusal("structure", "", "seats", len(plan.Seats), StructureSeatsMax)
	}
	if total := len(plan.Threads) + len(plan.Templates); total > StructureThreadsMax {
		return boundRefusal("structure", "", "threads", total, StructureThreadsMax)
	}
	for _, list := range [][]PlanThread{plan.Threads, plan.Templates} {
		for _, thread := range list {
			for _, bound := range []struct {
				field       string
				count, most int
			}{
				{string(PlanThreadConstraintParticipants), len(thread.Participants), PlanParticipantsMax},
				{string(PlanThreadConstraintWakeups), len(thread.Wakeups), PlanWakeupsMax},
				{string(PlanThreadConstraintDocuments), len(thread.Documents), PlanDocumentsMax},
			} {
				if bound.count > bound.most {
					return boundRefusal("thread", string(thread.Key), bound.field, bound.count, bound.most)
				}
			}
		}
	}
	return nil
}

func boundRefusal(resource, key, field string, count, most int) *Refusal {
	return planRefusal(PlanProblemTooMany, resource, key, field, fmt.Sprintf("There are %d %s, more than %d.", count, field, most),
		fmt.Sprintf("Keep %d at most.", most))
}
