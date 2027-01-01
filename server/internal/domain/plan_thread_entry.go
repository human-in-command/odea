package domain

type PlanThreadEntry struct {
	OwnerUserID int64
	Plan        StructurePlan
	Key         PlanThreadKey
	HeldSeat    SeatKey
}

func (entry PlanThreadEntry) LetsIn(actor Actor) bool {
	if actor.Kind != ActorSession || actor.UserID <= 0 || actor.UserID != entry.OwnerUserID {
		return false
	}
	member := CrewMember{Party: PlanPartyOwnerAgents}
	if entry.HeldSeat != "" {
		member = CrewMember{Party: PlanPartySeat, Seat: entry.HeldSeat}
	}
	return findPlanThread(entry.Plan.Threads, entry.Key).lists(member)
}
