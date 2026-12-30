package domain

import "strings"

type StepStatusEvent struct {
	Actor        EventActor       `json:"actor"`
	Body         string           `json:"body"`
	From         ThreadStepStatus `json:"from"`
	PreviousBody string           `json:"previous_body,omitempty"`
	StepID       int64            `json:"step_id,omitempty"`
	To           ThreadStepStatus `json:"to"`
}

func (StepStatusEvent) Kind() EventKind { return EventKindStepStatus }
func (StepStatusEvent) threadEvent()    {}

func (e StepStatusEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" || strings.TrimSpace(e.Body) == "" || !e.From.Valid() || !e.To.Valid() {
		return ErrIncompleteEvent
	}
	return nil
}
