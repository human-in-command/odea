package domain

type StructureReadySessions string

const (
	StructureReadyEverySession StructureReadySessions = "every"
	StructureReadyOneSession   StructureReadySessions = "one"
)

func AllStructureReadySessions() []StructureReadySessions {
	return []StructureReadySessions{StructureReadyEverySession, StructureReadyOneSession}
}

func (value StructureReadySessions) Valid() bool { return inList(value, AllStructureReadySessions()) }
