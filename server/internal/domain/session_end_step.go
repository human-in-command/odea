package domain

import "odea/shared/apiv3"

type SessionEndStep string

const (
	SessionEndStepNone       SessionEndStep = "none"
	SessionEndStepRequested  SessionEndStep = "requested"
	SessionEndStepInProgress SessionEndStep = "in_progress"
	SessionEndStepDone       SessionEndStep = "done"
	SessionEndStepFailed     SessionEndStep = "failed"
	SessionEndStepRejected   SessionEndStep = "rejected"
	SessionEndStepCancelled  SessionEndStep = "cancelled"
)

func SessionEndStepOf(state apiv3.ActionState) SessionEndStep {
	switch state {
	case apiv3.ActionStateRequested:
		return SessionEndStepRequested
	case apiv3.ActionStateInProgress:
		return SessionEndStepInProgress
	case apiv3.ActionStateDone:
		return SessionEndStepDone
	case apiv3.ActionStateFailed:
		return SessionEndStepFailed
	case apiv3.ActionStateRejected:
		return SessionEndStepRejected
	case apiv3.ActionStateCancelled:
		return SessionEndStepCancelled
	default:
		return SessionEndStepNone
	}
}

func AllSessionEndSteps() []SessionEndStep {
	return []SessionEndStep{
		SessionEndStepNone, SessionEndStepRequested, SessionEndStepInProgress, SessionEndStepDone,
		SessionEndStepFailed, SessionEndStepRejected, SessionEndStepCancelled,
	}
}
