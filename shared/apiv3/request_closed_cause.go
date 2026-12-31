package apiv3

type RequestClosedCause string

const (
	RequestClosedCauseLeftThread   RequestClosedCause = "left_thread"
	RequestClosedCauseSessionEnded RequestClosedCause = "session_ended"
	RequestClosedCauseExpired      RequestClosedCause = "expired"
)

func AllRequestClosedCauses() []RequestClosedCause {
	return []RequestClosedCause{
		RequestClosedCauseLeftThread,
		RequestClosedCauseSessionEnded,
		RequestClosedCauseExpired,
	}
}

func (c RequestClosedCause) Valid() bool {
	switch c {
	case RequestClosedCauseLeftThread, RequestClosedCauseSessionEnded, RequestClosedCauseExpired:
		return true
	default:
		return false
	}
}
