package domain

type StructureGestureKind string

const (
	StructureGestureOpenThread    StructureGestureKind = "open_thread"
	StructureGestureEnterThread   StructureGestureKind = "enter_thread"
	StructureGestureLeaveThread   StructureGestureKind = "leave_thread"
	StructureGestureLaunchSession StructureGestureKind = "launch_session"
	StructureGestureQuestionOwner StructureGestureKind = "question_owner"
	StructureGestureCloseThread   StructureGestureKind = "close_thread"
	StructureGestureWake          StructureGestureKind = "wake"
	StructureGestureRenameThread  StructureGestureKind = "rename_thread"
	StructureGestureReopenThread  StructureGestureKind = "reopen_thread"
	StructureGestureChangeLevel   StructureGestureKind = "change_level"
	StructureGestureReply         StructureGestureKind = "reply"
	StructureGestureAlertAbove    StructureGestureKind = "alert_above"
)

func AllStructureGestureKinds() []StructureGestureKind {
	return []StructureGestureKind{
		StructureGestureOpenThread, StructureGestureEnterThread, StructureGestureLeaveThread,
		StructureGestureLaunchSession, StructureGestureQuestionOwner, StructureGestureCloseThread,
		StructureGestureWake, StructureGestureRenameThread, StructureGestureReopenThread,
		StructureGestureChangeLevel, StructureGestureReply, StructureGestureAlertAbove,
	}
}

func (value StructureGestureKind) Valid() bool { return inList(value, AllStructureGestureKinds()) }

func (value StructureGestureKind) asJudged() StructureGestureKind {
	if value == StructureGestureAlertAbove {
		return StructureGestureWake
	}
	return value
}

func (value StructureGestureKind) isOnlyObserved() bool {
	return value == StructureGestureLaunchSession || value == StructureGestureChangeLevel || value == StructureGestureQuestionOwner
}
