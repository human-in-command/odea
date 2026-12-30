package domain

type RequestFollowupSessionState string

const (
	RequestFollowupSessionStateWorking RequestFollowupSessionState = "working"
	RequestFollowupSessionStateAsleep  RequestFollowupSessionState = "asleep"
	RequestFollowupSessionStateAtRest  RequestFollowupSessionState = "at_rest"
	RequestFollowupSessionStateEnded   RequestFollowupSessionState = "ended"
)

func AllRequestFollowupSessionStates() []RequestFollowupSessionState {
	return []RequestFollowupSessionState{
		RequestFollowupSessionStateWorking, RequestFollowupSessionStateAsleep,
		RequestFollowupSessionStateAtRest, RequestFollowupSessionStateEnded,
	}
}

func (s RequestFollowupSessionState) Valid() bool {
	return inList(s, AllRequestFollowupSessionStates())
}
