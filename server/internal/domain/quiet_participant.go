package domain

import "encoding/json"

type QuietMessageFacts struct {
	IsSystem      bool
	Event         string
	EventData     []byte
	IsAimedAtIt   bool
	IsFromOwner   bool
	IsRequestToIt bool
	IsAnswerToIt  bool
}

func (facts QuietMessageFacts) CallsParticipant() bool {
	if facts.IsSystem {
		return isWakeUpRinging(facts.Event, facts.EventData) ||
			(facts.IsAimedAtIt && CarriesSystemAnswer(facts.Event, facts.EventData))
	}
	return facts.IsFromOwner || facts.IsRequestToIt || facts.IsAnswerToIt
}

func isWakeUpRinging(event string, eventData []byte) bool {
	if event != string(EventKindWake) || len(eventData) == 0 {
		return false
	}
	var ring WakeEvent
	return json.Unmarshal(eventData, &ring) == nil && ring.What == WakeWhatOccurrence
}
