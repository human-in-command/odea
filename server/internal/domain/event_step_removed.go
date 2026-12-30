package domain

import "strings"

type StepRemovedEvent struct {
	Actor  EventActor       `json:"actor"`
	Body   string           `json:"body"`
	Status ThreadStepStatus `json:"status,omitempty"`
	StepID int64            `json:"step_id,omitempty"`
}

func (StepRemovedEvent) Kind() EventKind { return EventKindStepRemoved }
func (StepRemovedEvent) threadEvent()    {}

func (e StepRemovedEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" || strings.TrimSpace(e.Body) == "" {
		return ErrIncompleteEvent
	}
	return nil
}
