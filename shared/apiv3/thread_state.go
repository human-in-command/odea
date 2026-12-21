package apiv3

// ThreadState is the lifecycle state of a thread (threads.state).
type ThreadState string

// Thread lifecycle states.
const (
	ThreadStateOpen     ThreadState = "open"
	ThreadStateClosed   ThreadState = "closed"
	ThreadStateArchived ThreadState = "archived"
)

// AllThreadStates returns every thread state.
func AllThreadStates() []ThreadState {
	return []ThreadState{ThreadStateOpen, ThreadStateClosed, ThreadStateArchived}
}

// Valid reports whether s is one of the closed list.
func (s ThreadState) Valid() bool {
	switch s {
	case ThreadStateOpen, ThreadStateClosed, ThreadStateArchived:
		return true
	default:
		return false
	}
}
