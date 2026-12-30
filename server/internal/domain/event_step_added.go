package domain

import "strings"

type StepAddedEvent struct {
	Actor  EventActor       `json:"actor"`
	Body   string           `json:"body"`
	Status ThreadStepStatus `json:"status"`
	StepID int64            `json:"step_id,omitempty"`
}

func (StepAddedEvent) Kind() EventKind { return EventKindStepAdded }
func (StepAddedEvent) threadEvent()    {}

func (e StepAddedEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" || strings.TrimSpace(e.Body) == "" || !e.Status.Valid() {
		return ErrIncompleteEvent
	}
	return nil
}
