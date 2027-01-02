package domain

type CrewRemovalThreadObject string

const (
	CrewRemovalThreadObjectThread   CrewRemovalThreadObject = "thread"
	CrewRemovalThreadObjectTemplate CrewRemovalThreadObject = "template"
)

func AllCrewRemovalThreadObjects() []CrewRemovalThreadObject {
	return []CrewRemovalThreadObject{
		CrewRemovalThreadObjectThread,
		CrewRemovalThreadObjectTemplate,
	}
}

func (value CrewRemovalThreadObject) Valid() bool {
	return inList(value, AllCrewRemovalThreadObjects())
}
