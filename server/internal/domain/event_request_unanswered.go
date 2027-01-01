package domain

import "fmt"

const seatLeftStructure = "the seat that held it is no longer in the structure"

type RequestUnansweredEvent struct {
	RequestID int64 `json:"request_id"`
}

func (RequestUnansweredEvent) Kind() EventKind { return EventKindRequestUnanswered }
func (RequestUnansweredEvent) threadEvent()    {}

func (closed RequestUnansweredEvent) Required() error {
	if closed.RequestID <= 0 {
		return ErrIncompleteEvent
	}
	return nil
}

func (closed RequestUnansweredEvent) Line() string {
	return fmt.Sprintf("Request #%d is closed without an answer: %s, and nobody takes it over.", closed.RequestID, seatLeftStructure)
}

func (closed RequestUnansweredEvent) LineToRequester() string {
	return fmt.Sprintf("Odea: your request #%d is closed without an answer: %s, and nobody takes it over. Ask someone else with a new request.", closed.RequestID, seatLeftStructure)
}
