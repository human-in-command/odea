package domain

func (plan StructurePlan) SessionsWhenFull() PlanCount {
	total := 0
	for _, seat := range plan.Seats {
		if seat.HeldBy.Unlimited {
			return PlanCount{Unlimited: true}
		}
		total += seat.HeldBy.AtMost
	}
	return PlanCount{AtMost: total}
}

func (plan StructurePlan) ThreadsOpenToOutside() []PlanThread {
	var open []PlanThread
	for _, list := range [][]PlanThread{plan.Threads, plan.Templates} {
		for _, thread := range list {
			if len(thread.Documents) > 0 && thread.hasParty(PlanPartyOutside) {
				open = append(open, thread)
			}
		}
	}
	return open
}
