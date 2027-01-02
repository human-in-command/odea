package domain

type ReinforcementReason string

const (
	ReinforcementNoPlace  ReinforcementReason = "no_place"
	ReinforcementNoAgent  ReinforcementReason = "no_agent"
	ReinforcementObserved ReinforcementReason = "observed"
)

func AllReinforcementReasons() []ReinforcementReason {
	return []ReinforcementReason{ReinforcementNoPlace, ReinforcementNoAgent, ReinforcementObserved}
}

func (value ReinforcementReason) Valid() bool { return inList(value, AllReinforcementReasons()) }
