package domain

func (plan StructurePlan) SessionsWhenFull() PlanCount {
	return plan.sessionsWhenFullUnder("")
}

func (plan StructurePlan) sessionsWhenFullUnder(above SeatKey) PlanCount {
	var total PlanCount
	for _, seat := range plan.Seats {
		if seat.Above != above {
			continue
		}
		under := plan.sessionsWhenFullUnder(seat.Key)
		if limit := seat.SessionsUnder; limit != nil && !under.isWithin(*limit) {
			under = PlanCount{AtMost: *limit}
		}
		total = total.plus(seat.HeldBy).plus(under)
	}
	return total
}

func (count PlanCount) isWithin(limit int) bool { return !count.Unlimited && count.AtMost <= limit }

func (count PlanCount) plus(other PlanCount) PlanCount {
	if count.Unlimited || other.Unlimited {
		return PlanCount{Unlimited: true}
	}
	return PlanCount{AtMost: count.AtMost + other.AtMost}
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
