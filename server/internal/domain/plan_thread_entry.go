package domain

type PlanThreadEntry struct {
	OwnerUserID  int64
	Plan         StructurePlan
	Kind         StructureObject
	Key          PlanThreadKey
	HeldSeat     SeatKey
	HasColleague bool
	Approval     ThreadApproval
}

func (entry PlanThreadEntry) LetsIn(actor Actor) bool {
	if actor.Kind != ActorSession || actor.UserID <= 0 || actor.UserID != entry.OwnerUserID {
		return false
	}
	member := CrewMember{Party: PlanPartyOwnerAgents}
	if entry.HeldSeat != "" {
		member = CrewMember{Party: PlanPartySeat, Seat: entry.HeldSeat}
	}
	if entry.Kind == StructureObjectTemplate {
		return !entry.HasColleague && findPlanThread(entry.Plan.Templates, entry.Key).lists(member)
	}
	return findPlanThread(entry.Plan.Threads, entry.Key).lists(member) && entry.Approval.opensPastTo(member.reader())
}
