package domain

type CrewChangeGesture string

const (
	CrewChangeInstall    CrewChangeGesture = "install"
	CrewChangeEditDraft  CrewChangeGesture = "edit_draft"
	CrewChangeValidate   CrewChangeGesture = "validate"
	CrewChangeReplace    CrewChangeGesture = "replace"
	CrewChangeRemove     CrewChangeGesture = "remove"
	CrewChangeSwitchMode CrewChangeGesture = "switch_mode"
	CrewChangeArchive    CrewChangeGesture = "archive"
	CrewChangeRestore    CrewChangeGesture = "restore"
)

func AllCrewChangeGestures() []CrewChangeGesture {
	return []CrewChangeGesture{
		CrewChangeInstall, CrewChangeEditDraft, CrewChangeValidate,
		CrewChangeReplace, CrewChangeRemove, CrewChangeSwitchMode,
		CrewChangeArchive, CrewChangeRestore,
	}
}

func (value CrewChangeGesture) Valid() bool { return inList(value, AllCrewChangeGestures()) }
