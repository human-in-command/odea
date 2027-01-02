package domain

type CrewRemovalSessionState string

const (
	CrewRemovalSessionActive    CrewRemovalSessionState = "active"
	CrewRemovalSessionAsleep    CrewRemovalSessionState = "asleep"
	CrewRemovalSessionLaunching CrewRemovalSessionState = "launching"
)

func AllCrewRemovalSessionStates() []CrewRemovalSessionState {
	return []CrewRemovalSessionState{
		CrewRemovalSessionActive,
		CrewRemovalSessionAsleep,
		CrewRemovalSessionLaunching,
	}
}

func (value CrewRemovalSessionState) Valid() bool {
	return inList(value, AllCrewRemovalSessionStates())
}
