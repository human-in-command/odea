package apiv3

// ThreadState is the lifecycle state of a thread (threads.state).
type ThreadState string

const (
	ThreadStateOpen     ThreadState = "open"
	ThreadStateClosed   ThreadState = "closed"
	ThreadStateArchived ThreadState = "archived"
)

func AllThreadStates() []ThreadState {
	return []ThreadState{ThreadStateOpen, ThreadStateClosed, ThreadStateArchived}
}

func (s ThreadState) Valid() bool {
	switch s {
	case ThreadStateOpen, ThreadStateClosed, ThreadStateArchived:
		return true
	default:
		return false
	}
}
