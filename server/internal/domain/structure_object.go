package domain

type StructureObject string

const (
	StructureObjectStructure StructureObject = "structure"
	StructureObjectSeat      StructureObject = "seat"
	StructureObjectThread    StructureObject = "thread"
	StructureObjectTemplate  StructureObject = "template"
)

func AllStructureObjects() []StructureObject {
	return []StructureObject{StructureObjectStructure, StructureObjectSeat, StructureObjectThread, StructureObjectTemplate}
}

func (value StructureObject) Valid() bool { return inList(value, AllStructureObjects()) }
