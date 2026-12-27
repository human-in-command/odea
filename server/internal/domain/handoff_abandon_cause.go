package domain

type HandoffAbandonCause string

const (
	HandoffAbandonNoteExpired          HandoffAbandonCause = "note_expired"
	HandoffAbandonLaunchRefused        HandoffAbandonCause = "launch_refused"
	HandoffAbandonLaunchFailed         HandoffAbandonCause = "launch_failed"
	HandoffAbandonSuccessorNotDeclared HandoffAbandonCause = "successor_not_declared"
	HandoffAbandonSessionEnded         HandoffAbandonCause = "session_ended"
	HandoffAbandonSleepCancelled       HandoffAbandonCause = "sleep_cancelled"
	HandoffAbandonOther                HandoffAbandonCause = "other"
)

func AllHandoffAbandonCauses() []HandoffAbandonCause {
	return []HandoffAbandonCause{
		HandoffAbandonNoteExpired,
		HandoffAbandonLaunchRefused,
		HandoffAbandonLaunchFailed,
		HandoffAbandonSuccessorNotDeclared,
		HandoffAbandonSessionEnded,
		HandoffAbandonSleepCancelled,
		HandoffAbandonOther,
	}
}

func (c HandoffAbandonCause) Valid() bool { return inList(c, AllHandoffAbandonCauses()) }

// HandoffAbandonCauseOf reads a stored cause. A row without a cause, written
// before the cause was recorded, reads as HandoffAbandonOther.
func HandoffAbandonCauseOf(stored string) HandoffAbandonCause {
	if c := HandoffAbandonCause(stored); c.Valid() {
		return c
	}
	return HandoffAbandonOther
}

// LaunchAbandonCause is the cause of a handoff whose successor launch action
// ended in actionState without a session: a refusal by the connector is a
// refused launch, every other end is a failed one.
func LaunchAbandonCause(actionState string) HandoffAbandonCause {
	if actionState == ActionStateRejected {
		return HandoffAbandonLaunchRefused
	}
	return HandoffAbandonLaunchFailed
}
