package domain

import "encoding/json"

type QuietMessageFacts struct {
	IsSystem         bool
	Event            string
	EventData        []byte
	SessionLineageID int64
	IsAimedAtIt      bool
	IsFromOwner      bool
	IsRequestToIt    bool
	IsAnswerToIt     bool
}

func (facts QuietMessageFacts) CallsParticipant() bool {
	if facts.IsSystem {
		return isWakeUpRinging(facts.Event, facts.EventData, facts.SessionLineageID) ||
			(facts.IsAimedAtIt && CarriesSystemAnswer(facts.Event, facts.EventData))
	}
	return facts.IsFromOwner || facts.IsRequestToIt || facts.IsAnswerToIt
}

func isWakeUpRinging(event string, eventData []byte, lineageID int64) bool {
	if event != string(EventKindWake) || len(eventData) == 0 {
		return false
	}
	var ring storedWakeTargets
	return json.Unmarshal(eventData, &ring) == nil && ring.What == WakeWhatOccurrence && ring.reachesLineage(lineageID)
}
