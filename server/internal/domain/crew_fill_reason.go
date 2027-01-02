package domain

type CrewFillReason string

const (
	CrewFillNoProject    CrewFillReason = "no_project"
	CrewFillNoMachine    CrewFillReason = "no_machine"
	CrewFillNoAgent      CrewFillReason = "no_agent"
	CrewFillLevelMax     CrewFillReason = "level_max"
	CrewFillNoPlace      CrewFillReason = "no_place"
	CrewFillLaunchFailed CrewFillReason = "launch_failed"
)

func AllCrewFillReasons() []CrewFillReason {
	return []CrewFillReason{
		CrewFillNoProject, CrewFillNoMachine, CrewFillNoAgent, CrewFillLevelMax, CrewFillNoPlace, CrewFillLaunchFailed,
	}
}

func (value CrewFillReason) Valid() bool { return inList(value, AllCrewFillReasons()) }
