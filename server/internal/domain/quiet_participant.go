package domain

import "encoding/json"

type QuietMessageFacts struct {
	IsSystem          bool
	Event             string
	EventData         []byte
	SessionLineageID  int64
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
		if wake, isOccurrence := wakeUpOccurrence(facts.Event, facts.EventData); isOccurrence {
			if wake.Self || len(wake.TargetLineages) > 0 {
				return wake.reachesLineage(facts.SessionLineageID)
			}
			return !facts.IsLeftToColleague && wake.reachesLineage(facts.SessionLineageID)
		}
		return !facts.IsLeftToColleague && facts.IsWokenForSeat && facts.IsAimedAtIt
	}
	if facts.IsRequestToIt || facts.IsAnswerToIt {
		return true
	}
	return !facts.IsLeftToColleague && (facts.IsFromOwner || facts.IsWokenForSeat)
}

func wakeUpOccurrence(event string, eventData []byte) (storedWakeTargets, bool) {
	if event != string(EventKindWake) || len(eventData) == 0 {
		return storedWakeTargets{}, false
	}
	var ring storedWakeTargets
	if json.Unmarshal(eventData, &ring) != nil || ring.What != WakeWhatOccurrence {
		return storedWakeTargets{}, false
	}
	return ring, true
}
