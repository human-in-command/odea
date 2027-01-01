package domain

type StructureVersionState string

const (
	StructureVersionDraft     StructureVersionState = "draft"
	StructureVersionValidated StructureVersionState = "validated"
)

func AllStructureVersionStates() []StructureVersionState {
	return []StructureVersionState{StructureVersionDraft, StructureVersionValidated}
}

func (value StructureVersionState) Valid() bool { return inList(value, AllStructureVersionStates()) }
