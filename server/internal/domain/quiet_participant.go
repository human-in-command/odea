package domain

import "encoding/json"

type QuietMessageFacts struct {
	IsSystem          bool
	Event             string
	EventData         []byte
	IsAimedAtIt       bool
	IsFromOwner       bool
	IsRequestToIt     bool
	IsAnswerToIt      bool
	IsWokenForSeat    bool
	IsLeftToColleague bool
}

func (facts QuietMessageFacts) CallsParticipant() bool {
	if facts.IsSystem {
		if facts.IsAimedAtIt && CarriesSystemAnswer(facts.Event, facts.EventData) {
			return true
		}
		return !facts.IsLeftToColleague &&
			(isWakeUpRinging(facts.Event, facts.EventData) || (facts.IsWokenForSeat && facts.IsAimedAtIt))
	}
	if facts.IsRequestToIt || facts.IsAnswerToIt {
		return true
	}
	return !facts.IsLeftToColleague && (facts.IsFromOwner || facts.IsWokenForSeat)
}

func isWakeUpRinging(event string, eventData []byte) bool {
	if event != string(EventKindWake) || len(eventData) == 0 {
		return false
	}
	var ring WakeEvent
	return json.Unmarshal(eventData, &ring) == nil && ring.What == WakeWhatOccurrence
}
