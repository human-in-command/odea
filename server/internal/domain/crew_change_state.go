package domain

type CrewChangeState string

const (
	CrewChangeApplied  CrewChangeState = "applied"
	CrewChangeWaiting  CrewChangeState = "waiting"
	CrewChangeReplaced CrewChangeState = "replaced"
)

func AllCrewChangeStates() []CrewChangeState {
	return []CrewChangeState{CrewChangeApplied, CrewChangeWaiting, CrewChangeReplaced}
}

func (value CrewChangeState) Valid() bool { return inList(value, AllCrewChangeStates()) }
