package domain

type ReinforcementReason string

const (
	ReinforcementNoPlace ReinforcementReason = "no_place"
	ReinforcementNoAgent ReinforcementReason = "no_agent"
)

func AllReinforcementReasons() []ReinforcementReason {
	return []ReinforcementReason{ReinforcementNoPlace, ReinforcementNoAgent}
}

func (value ReinforcementReason) Valid() bool { return inList(value, AllReinforcementReasons()) }
