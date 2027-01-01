package domain

type CrewMode string

const (
	CrewObserves CrewMode = "observe"
	CrewBlocks   CrewMode = "block"
)

func AllCrewModes() []CrewMode { return []CrewMode{CrewObserves, CrewBlocks} }

func (value CrewMode) Valid() bool { return inList(value, AllCrewModes()) }
