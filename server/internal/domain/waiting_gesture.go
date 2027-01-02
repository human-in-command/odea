package domain

type WaitingGesture string

const (
	WaitingEditDraft = WaitingGesture(CrewChangeEditDraft)
	WaitingValidate  = WaitingGesture(CrewChangeValidate)
	WaitingReplace   = WaitingGesture(CrewChangeReplace)
	WaitingRemove    = WaitingGesture(CrewChangeRemove)
)

func AllWaitingGestures() []WaitingGesture {
	return []WaitingGesture{WaitingEditDraft, WaitingValidate, WaitingReplace, WaitingRemove}
}

func (value WaitingGesture) Valid() bool { return inList(value, AllWaitingGestures()) }
