package domain

type RequestUnansweredCause string

const (
	RequestUnansweredSeatLeft    RequestUnansweredCause = "seat_left"
	RequestUnansweredCrewRemoved RequestUnansweredCause = "crew_removed"
	RequestUnansweredPastClosed  RequestUnansweredCause = "past_closed"
)

func AllRequestUnansweredCauses() []RequestUnansweredCause {
	return []RequestUnansweredCause{RequestUnansweredSeatLeft, RequestUnansweredCrewRemoved, RequestUnansweredPastClosed}
}

func (value RequestUnansweredCause) Valid() bool { return inList(value, AllRequestUnansweredCauses()) }

func (value RequestUnansweredCause) why() string {
	switch value {
	case RequestUnansweredCrewRemoved:
		return "the crew that held it was removed"
	case RequestUnansweredPastClosed:
		return "no seat that could take it over may read the past of this thread"
	default:
		return "the seat that held it is no longer in the structure"
	}
}
