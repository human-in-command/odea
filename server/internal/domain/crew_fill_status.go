package domain

type CrewFillStatus string

const (
	CrewFillLaunched CrewFillStatus = "launched"
	CrewFillFailed   CrewFillStatus = "failed"
)

func AllCrewFillStatuses() []CrewFillStatus {
	return []CrewFillStatus{CrewFillLaunched, CrewFillFailed}
}

func (value CrewFillStatus) Valid() bool { return inList(value, AllCrewFillStatuses()) }
