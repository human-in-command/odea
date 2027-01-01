package domain

type RequestMoveCause string

const (
	RequestMoveUnanswered   RequestMoveCause = "unanswered"
	RequestMoveSessionEnded RequestMoveCause = "session_ended"
	RequestMoveSeatFreed    RequestMoveCause = "seat_freed"
)

func AllRequestMoveCauses() []RequestMoveCause {
	return []RequestMoveCause{RequestMoveUnanswered, RequestMoveSessionEnded, RequestMoveSeatFreed}
}

func (value RequestMoveCause) Valid() bool { return inList(value, AllRequestMoveCauses()) }
