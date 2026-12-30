package apiv3

type SessionTerminationRequestState string

const (
	SessionTerminationRequestPending   SessionTerminationRequestState = "pending"
	SessionTerminationRequestApproved  SessionTerminationRequestState = "approved"
	SessionTerminationRequestRefused   SessionTerminationRequestState = "refused"
	SessionTerminationRequestWithdrawn SessionTerminationRequestState = "withdrawn"
)

func AllSessionTerminationRequestStates() []SessionTerminationRequestState {
	return []SessionTerminationRequestState{
		SessionTerminationRequestPending,
		SessionTerminationRequestApproved,
		SessionTerminationRequestRefused,
		SessionTerminationRequestWithdrawn,
	}
}

func (s SessionTerminationRequestState) Valid() bool {
	switch s {
	case SessionTerminationRequestPending, SessionTerminationRequestApproved,
		SessionTerminationRequestRefused, SessionTerminationRequestWithdrawn:
		return true
	default:
		return false
	}
}
