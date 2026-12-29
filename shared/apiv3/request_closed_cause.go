package apiv3

type RequestClosedCause string

const (
	RequestClosedCauseLeftThread   RequestClosedCause = "left_thread"
	RequestClosedCauseSessionEnded RequestClosedCause = "session_ended"
)

func AllRequestClosedCauses() []RequestClosedCause {
	return []RequestClosedCause{
		RequestClosedCauseLeftThread,
		RequestClosedCauseSessionEnded,
	}
}

func (c RequestClosedCause) Valid() bool {
	switch c {
	case RequestClosedCauseLeftThread, RequestClosedCauseSessionEnded:
		return true
	default:
		return false
	}
}
