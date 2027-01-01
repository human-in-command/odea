package domain

type RequestUnansweredCause string

const (
	RequestUnansweredSeatLeft    RequestUnansweredCause = "seat_left"
	RequestUnansweredCrewRemoved RequestUnansweredCause = "crew_removed"
)

func AllRequestUnansweredCauses() []RequestUnansweredCause {
	return []RequestUnansweredCause{RequestUnansweredSeatLeft, RequestUnansweredCrewRemoved}
}

func (value RequestUnansweredCause) Valid() bool { return inList(value, AllRequestUnansweredCauses()) }

func (value RequestUnansweredCause) why() string {
	if value == RequestUnansweredCrewRemoved {
		return "the crew that held it was removed"
	}
	return "the seat that held it is no longer in the structure"
}
