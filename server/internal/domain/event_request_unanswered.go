package domain

import "fmt"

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
	return fmt.Sprintf("Request #%d is closed without an answer: the seat that held it is no longer in the structure, and nobody takes it over.", closed.RequestID)
}
