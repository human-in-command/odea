package postgres

import (
	"strings"
	"testing"
)

func TestReplayAsksTheDatabaseOnlyForTheKeysItUses(t *testing.T) {
	launch, err := readReplayLaunch([]byte(`{"level": "advanced", "rank": 3, "reasoning": "low", "handoff_id": 4}`))
	if err != nil || launch.HandoffID != 4 || launch.Reasoning != "low" || launch.level != "advanced" {
		t.Errorf("launch = %+v, %v", launch, err)
	}
	if _, err := readReplayLaunch([]byte(`{"level": "advanced", "brief": "A private text."}`)); err == nil {
		t.Error("a key that was not asked for is read")
	}
	if _, err := readReplayKeys[replayEventFacts]([]byte(`{"cause": "requested", "session_id": 7, "confirmed": true}`)); err != nil {
		t.Errorf("event: %v", err)
	}
	if _, err := readReplayKeys[replayDocumentFacts]([]byte(`{"action": "ready", "deck": true, "document_id": 7}`)); err != nil {
		t.Errorf("document: %v", err)
	}
	if query := replayKeysSQL("m.event_data", replayEventKeys); !strings.Contains(query, `kept.key IN ('cause', 'session_id', 'confirmed')`) {
		t.Errorf("query = %s", query)
	}
}
