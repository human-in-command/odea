package domain

// ThreadReadLevel is how far an actor may read a thread.
type ThreadReadLevel string

// Thread read levels. Free is never read as participant, nor the reverse.
const (
	// ThreadReadParticipant: the actor reads the thread's content, from
	// ReadsFrom on.
	ThreadReadParticipant ThreadReadLevel = "participant"
	// ThreadReadFree: the actor is not a participant but may join the thread
	// by itself; it may know the thread exists, not read its content.
	ThreadReadFree ThreadReadLevel = "free"
	// ThreadReadNone: the actor may not know the thread exists.
	ThreadReadNone ThreadReadLevel = "none"
)

// AllThreadReadLevels returns every thread read level.
func AllThreadReadLevels() []ThreadReadLevel {
	return []ThreadReadLevel{ThreadReadParticipant, ThreadReadFree, ThreadReadNone}
}

// Valid reports whether l is one of the closed list.
func (l ThreadReadLevel) Valid() bool {
	switch l {
	case ThreadReadParticipant, ThreadReadFree, ThreadReadNone:
		return true
	default:
		return false
	}
}

// ThreadReadAccess is an actor's access to one thread. ReadsFrom is the
// first message id the actor may read; it is 0 unless Level is participant.
type ThreadReadAccess struct {
	Level     ThreadReadLevel
	ReadsFrom int64
}

// NoThreadReadAccess is the access of an actor that may not read the thread.
func NoThreadReadAccess() ThreadReadAccess {
	return ThreadReadAccess{Level: ThreadReadNone}
}

// ReadsContent reports whether the actor may read the thread's content.
func (a ThreadReadAccess) ReadsContent() bool {
	return a.Level == ThreadReadParticipant
}

// CanReadMessage reports whether the actor may read the message messageID.
func (a ThreadReadAccess) CanReadMessage(messageID int64) bool {
	return a.ReadsContent() && messageID >= a.ReadsFrom
}
