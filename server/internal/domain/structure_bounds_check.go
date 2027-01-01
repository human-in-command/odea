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
		return boundRefusal("structure", "", "seats", "seats", len(plan.Seats), StructureSeatsMax)
	}
	if total := len(plan.Threads) + len(plan.Templates); total > StructureThreadsMax {
		return boundRefusal("structure", "", "threads", "threads", total, StructureThreadsMax)
	}
	for _, seat := range plan.Seats {
		if refusal := seat.checkBounds(); refusal != nil {
			return refusal
		}
	}
	for _, list := range [][]PlanThread{plan.Threads, plan.Templates} {
		for _, thread := range list {
			if refusal := thread.checkBounds(); refusal != nil {
				return refusal
			}
		}
	}
	return nil
}

func (seat Seat) checkBounds() *Refusal {
	if count := len(seat.Key); count > SpaceKeyMax {
		return seatRefusal(PlanProblemSeatKey, "", SeatConstraintPlace, fmt.Sprintf("The key of a seat has %d characters.", count), planKeyAdvice)
	}
	if seat.OpensThreads == nil {
		return nil
	}
	field := string(SeatConstraintOpensThreads)
	if count := len(seat.OpensThreads.Templates); count > StructureThreadsMax {
		return boundRefusal("seat", string(seat.Key), field, "templates a seat opens threads from", count, StructureThreadsMax)
	}
	if count, most := len(seat.OpensThreads.OnRequestOf), len(AllSeatThreadRequesters()); count > most {
		return boundRefusal("seat", string(seat.Key), field, "parties a seat opens threads for", count, most)
	}
	return nil
}

func (thread PlanThread) checkBounds() *Refusal {
	type bound struct {
		field, what string
		count, most int
	}
	if count := len(thread.Key); count > SpaceKeyMax {
		return planRefusal(PlanProblemThreadKey, "thread", "", "key", fmt.Sprintf("The key of a thread has %d characters.", count), planKeyAdvice)
	}
	bounds := []bound{
		{string(PlanThreadConstraintParticipants), "participants in a thread", len(thread.Participants), PlanParticipantsMax},
		{string(PlanThreadConstraintWakeups), "wake-ups in a thread", len(thread.Wakeups), PlanWakeupsMax},
		{string(PlanThreadConstraintDocuments), "pinned documents in a thread", len(thread.Documents), PlanDocumentsMax},
		{string(PlanThreadConstraintEnd), "seats whose answer ends a thread", len(thread.End.Seats), StructureSeatsMax},
	}
	if len(thread.Wakeups) <= PlanWakeupsMax {
		for _, wakeup := range thread.Wakeups {
			bounds = append(bounds,
				bound{string(PlanThreadConstraintWakeups), "seats in a wake-up", len(wakeup.Seats), StructureSeatsMax},
				bound{string(PlanThreadConstraintWakeups), "days in a wake-up", len(wakeup.Days), len(AllPlanWeekdays())})
		}
	}
	for _, checked := range bounds {
		if checked.count > checked.most {
			return boundRefusal("thread", string(thread.Key), checked.field, checked.what, checked.count, checked.most)
		}
	}
	return nil
}

func boundRefusal(resource, key, field, what string, count, most int) *Refusal {
	return planRefusal(PlanProblemTooMany, resource, key, field, fmt.Sprintf("There are %d %s, more than %d.", count, what, most),
		fmt.Sprintf("Keep %d at most.", most))
}
