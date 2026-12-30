package domain

import "encoding/json"

func decodeStepAddedEvent(raw json.RawMessage, causedBy string) (StepAddedEvent, error) {
	var wire struct {
		Actor  flexActor `json:"actor"`
		AltBy  string    `json:"par"`
		AltWho string    `json:"qui"`
		Body   string    `json:"body"`
		By     string    `json:"by"`
		Status string    `json:"status"`
		StepID int64     `json:"step_id"`
		Who    string    `json:"who"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &wire); err != nil {
			return StepAddedEvent{}, err
		}
	}
	status := ThreadStepStatus(wire.Status)
	if status == "" {
		status = ThreadStepStatusToDiscuss
	}
	event := StepAddedEvent{
		Actor:  resolveActor(wire.Actor, wire.By, wire.AltBy, wire.AltWho, wire.Who),
		Body:   wire.Body,
		Status: status,
		StepID: wire.StepID,
	}
	applyCausedBy(&event.Actor, causedBy)
	return event, event.Required()
}

func decodeStepStatusEvent(raw json.RawMessage, causedBy string) (StepStatusEvent, error) {
	var wire struct {
		Actor        flexActor `json:"actor"`
		AltBy        string    `json:"par"`
		AltWho       string    `json:"qui"`
		Body         string    `json:"body"`
		By           string    `json:"by"`
		From         string    `json:"from"`
		PreviousBody string    `json:"previous_body"`
		StepID       int64     `json:"step_id"`
		To           string    `json:"to"`
		Who          string    `json:"who"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &wire); err != nil {
			return StepStatusEvent{}, err
		}
	}
	event := StepStatusEvent{
		Actor:        resolveActor(wire.Actor, wire.By, wire.AltBy, wire.AltWho, wire.Who),
		Body:         wire.Body,
		From:         ThreadStepStatus(wire.From),
		PreviousBody: wire.PreviousBody,
		StepID:       wire.StepID,
		To:           ThreadStepStatus(wire.To),
	}
	applyCausedBy(&event.Actor, causedBy)
	return event, event.Required()
}

func decodeStepRemovedEvent(raw json.RawMessage, causedBy string) (StepRemovedEvent, error) {
	var wire struct {
		Actor  flexActor `json:"actor"`
		AltBy  string    `json:"par"`
		AltWho string    `json:"qui"`
		Body   string    `json:"body"`
		By     string    `json:"by"`
		Status string    `json:"status"`
		StepID int64     `json:"step_id"`
		Who    string    `json:"who"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &wire); err != nil {
			return StepRemovedEvent{}, err
		}
	}
	event := StepRemovedEvent{
		Actor:  resolveActor(wire.Actor, wire.By, wire.AltBy, wire.AltWho, wire.Who),
		Body:   wire.Body,
		Status: ThreadStepStatus(wire.Status),
		StepID: wire.StepID,
	}
	applyCausedBy(&event.Actor, causedBy)
	return event, event.Required()
}
