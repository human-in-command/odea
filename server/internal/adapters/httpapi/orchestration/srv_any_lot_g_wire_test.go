package orchestration

import (
	"encoding/json"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
)

func TestSrvAnyLotGOrchestrationWireParity(t *testing.T) {
	t.Parallel()

	t.Run("modelSelectionLevelEntryJSON filling optionalNull", func(t *testing.T) {
		absent, _ := json.Marshal(modelSelectionLevelEntryJSON{Candidates: []modelSelectionCandidateJSON{}})
		nullVal, _ := json.Marshal(modelSelectionLevelEntryJSON{Candidates: []modelSelectionCandidateJSON{}, Filling: httpx.OptNull[float64]()})
		numVal, _ := json.Marshal(modelSelectionLevelEntryJSON{Candidates: []modelSelectionCandidateJSON{}, Filling: httpx.OptValue(42.5)})
		if string(absent) != `{"rank":0,"slug":"","role":"","saturated":false,"explanation":"","candidates":[]}` {
			t.Fatalf("absent filling = %s", absent)
		}
		if string(nullVal) != `{"rank":0,"slug":"","role":"","saturated":false,"explanation":"","candidates":[],"filling":null}` {
			t.Fatalf("null filling = %s", nullVal)
		}
		if string(numVal) != `{"rank":0,"slug":"","role":"","saturated":false,"explanation":"","candidates":[],"filling":42.5}` {
			t.Fatalf("value filling = %s", numVal)
		}
	})
}
