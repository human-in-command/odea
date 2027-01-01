package apiv3

import "slices"

type StructureGestureKind string

const (
	StructureGestureOpenThread    StructureGestureKind = "open_thread"
	StructureGestureEnterThread   StructureGestureKind = "enter_thread"
	StructureGestureLeaveThread   StructureGestureKind = "leave_thread"
	StructureGestureLaunchSession StructureGestureKind = "launch_session"
	StructureGestureCloseThread   StructureGestureKind = "close_thread"
	StructureGestureWake          StructureGestureKind = "wake"
	StructureGestureRenameThread  StructureGestureKind = "rename_thread"
	StructureGestureReopenThread  StructureGestureKind = "reopen_thread"
)

func AllStructureGestureKinds() []StructureGestureKind {
	return []StructureGestureKind{
		StructureGestureOpenThread, StructureGestureEnterThread, StructureGestureLeaveThread, StructureGestureLaunchSession,
		StructureGestureCloseThread, StructureGestureWake, StructureGestureRenameThread, StructureGestureReopenThread,
	}
}

func (value StructureGestureKind) Valid() bool {
	return slices.Contains(AllStructureGestureKinds(), value)
}
