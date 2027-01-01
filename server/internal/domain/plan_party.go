package domain

type PlanParty string

const (
	PlanPartySeat        PlanParty = "seat"
	PlanPartyOwner       PlanParty = "owner"
	PlanPartyOwnerAgents PlanParty = "owner_agents"
	PlanPartyOutside     PlanParty = "outside"
)

func AllPlanParties() []PlanParty {
	return []PlanParty{PlanPartySeat, PlanPartyOwner, PlanPartyOwnerAgents, PlanPartyOutside}
}

func (value PlanParty) Valid() bool { return inList(value, AllPlanParties()) }
