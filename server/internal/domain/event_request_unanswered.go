package domain

import "fmt"

type RequestUnansweredEvent struct {
	RequestID int64                  `json:"request_id"`
	Cause     RequestUnansweredCause `json:"cause"`
}

func (RequestUnansweredEvent) Kind() EventKind { return EventKindRequestUnanswered }
func (RequestUnansweredEvent) threadEvent()    {}

func (closed RequestUnansweredEvent) Required() error {
	if closed.RequestID <= 0 || !closed.Cause.Valid() {
		return ErrIncompleteEvent
	}
	return nil
}

func (closed RequestUnansweredEvent) Line() string {
	return fmt.Sprintf("Request #%d is closed without an answer: %s, and nobody takes it over.", closed.RequestID, closed.Cause.why())
}

func (closed RequestUnansweredEvent) LineToRequester() string {
	return fmt.Sprintf("Odea: your request #%d is closed without an answer: %s, and nobody takes it over. Ask someone else with a new request.", closed.RequestID, closed.Cause.why())
}
