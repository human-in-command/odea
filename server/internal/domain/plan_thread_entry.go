package domain

type PlanThreadEntry struct {
	OwnerUserID  int64
	Plan         StructurePlan
	Kind         StructureObject
	Key          PlanThreadKey
	HeldSeat     SeatKey
	HasColleague bool
}

func (entry PlanThreadEntry) LetsIn(actor Actor) bool {
	if actor.Kind != ActorSession || actor.UserID <= 0 || actor.UserID != entry.OwnerUserID {
		return false
	}
	return !entry.isSeatTaken() && entry.thread().lists(entry.entrant(actor.UserID))
}

func (entry PlanThreadEntry) WakeRuleOf(accountID, sessionID int64) PlanWakeRule {
	rule := PlanWakeRule{Sessions: []int64{sessionID}}
	if entry.thread().leavesAsleep(entry.entrant(accountID)) {
		rule.Quiet = rule.Sessions
	}
	return rule
}

func (entry PlanThreadEntry) entrant(accountID int64) CrewMember {
	switch {
	case accountID != entry.OwnerUserID:
		return CrewMember{Party: PlanPartyOutside}
	case entry.HeldSeat != "":
		return CrewMember{Party: PlanPartySeat, Seat: entry.HeldSeat}
	default:
		return CrewMember{Party: PlanPartyOwnerAgents}
	}
}

func (entry PlanThreadEntry) isSeatTaken() bool {
	return entry.Kind == StructureObjectTemplate && entry.HasColleague
}

func (entry PlanThreadEntry) thread() PlanThread {
	if entry.Kind == StructureObjectTemplate {
		return findPlanThread(entry.Plan.Templates, entry.Key)
	}
	return findPlanThread(entry.Plan.Threads, entry.Key)
}
