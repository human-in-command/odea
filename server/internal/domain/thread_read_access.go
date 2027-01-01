package domain

type ThreadReadLevel string

// Thread read levels. Free is never read as participant, nor the reverse.
const (
	ThreadReadParticipant ThreadReadLevel = "participant"
	ThreadReadFree        ThreadReadLevel = "free"
	ThreadReadNone        ThreadReadLevel = "none"
)

func AllThreadReadLevels() []ThreadReadLevel {
	return []ThreadReadLevel{ThreadReadParticipant, ThreadReadFree, ThreadReadNone}
}

func (l ThreadReadLevel) Valid() bool {
	switch l {
	case ThreadReadParticipant, ThreadReadFree, ThreadReadNone:
		return true
	default:
		return false
	}
}

type ThreadReadAccess struct {
	Level     ThreadReadLevel
	ReadsFrom int64
}

func NoThreadReadAccess() ThreadReadAccess {
	return ThreadReadAccess{Level: ThreadReadNone}
}

func (a ThreadReadAccess) ReadsContent() bool {
	return a.Level == ThreadReadParticipant
}

func (a ThreadReadAccess) CanReadMessage(messageID int64) bool {
	return a.ReadsContent() && messageID >= a.ReadsFrom
}
