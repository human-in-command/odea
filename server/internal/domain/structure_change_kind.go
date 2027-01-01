package domain

type StructureChangeKind string

const (
	StructureChangeAdded   StructureChangeKind = "added"
	StructureChangeRemoved StructureChangeKind = "removed"
	StructureChangeEdited  StructureChangeKind = "edited"
)

func AllStructureChangeKinds() []StructureChangeKind {
	return []StructureChangeKind{StructureChangeAdded, StructureChangeRemoved, StructureChangeEdited}
}

func (value StructureChangeKind) Valid() bool { return inList(value, AllStructureChangeKinds()) }
