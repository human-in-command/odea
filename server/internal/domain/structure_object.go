package domain

type StructureObject string

const (
	StructureObjectStructure StructureObject = "structure"
	StructureObjectSeat      StructureObject = "seat"
	StructureObjectThread    StructureObject = "thread"
	StructureObjectTemplate  StructureObject = "template"
	StructureObjectDocument  StructureObject = "document"
)

func AllStructureObjects() []StructureObject {
	return []StructureObject{
		StructureObjectStructure, StructureObjectSeat, StructureObjectThread, StructureObjectTemplate, StructureObjectDocument,
	}
}

func (value StructureObject) Valid() bool { return inList(value, AllStructureObjects()) }
