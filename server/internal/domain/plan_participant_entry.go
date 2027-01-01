package domain

type PlanParticipantEntry string

const (
	PlanParticipantPresent  PlanParticipantEntry = "present"
	PlanParticipantMayEnter PlanParticipantEntry = "may_enter"
)

func AllPlanParticipantEntries() []PlanParticipantEntry {
	return []PlanParticipantEntry{PlanParticipantPresent, PlanParticipantMayEnter}
}

func (value PlanParticipantEntry) Valid() bool { return inList(value, AllPlanParticipantEntries()) }
