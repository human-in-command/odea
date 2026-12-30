package domain

type SessionEndCardState string

const (
	SessionEndCardPending SessionEndCardState = "pending"
	SessionEndCardEnding  SessionEndCardState = "ending"
	SessionEndCardStalled SessionEndCardState = "stalled"
)

func SessionEndCardOf(request SessionTerminationRequestState, sessionOpen bool, step SessionEndStep) (SessionEndCardState, bool) {
	if !sessionOpen {
		return "", false
	}
	switch request {
	case SessionTerminationRequestPending:
		return SessionEndCardPending, true
	case SessionTerminationRequestApproved:
		switch step {
		case SessionEndStepRequested, SessionEndStepInProgress, SessionEndStepDone:
			return SessionEndCardEnding, true
		default:
			return SessionEndCardStalled, true
		}
	default:
		return "", false
	}
}

func SessionEndNeedsAttention(state SessionEndCardState) bool {
	return state == SessionEndCardPending || state == SessionEndCardStalled
}

func AllSessionEndCardStates() []SessionEndCardState {
	return []SessionEndCardState{SessionEndCardPending, SessionEndCardEnding, SessionEndCardStalled}
}
