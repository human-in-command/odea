package domain

type StructureChangeState string

const (
	StructureChangeApplied  StructureChangeState = "applied"
	StructureChangePending  StructureChangeState = "pending"
	StructureChangeRefused  StructureChangeState = "refused"
	StructureChangeClosed   StructureChangeState = "closed"
	StructureChangeOutdated StructureChangeState = "outdated"
)

func AllStructureChangeStates() []StructureChangeState {
	return []StructureChangeState{
		StructureChangeApplied, StructureChangePending, StructureChangeRefused, StructureChangeClosed, StructureChangeOutdated,
	}
}

func (value StructureChangeState) Valid() bool { return inList(value, AllStructureChangeStates()) }
