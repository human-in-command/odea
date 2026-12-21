package orchestration

import (
	"encoding/json"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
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

	t.Run("deliveryBreadcrumbItem external author preserves handle null", func(t *testing.T) {
		ext := deliveryBreadcrumbItem(domain.DeliveryItem{MessageID: 1, AuthorExternal: true, AuthorName: "Guest"})
		bExt, err := json.Marshal(ext.Breadcrumb.From)
		if err != nil {
			t.Fatal(err)
		}
		if string(bExt) != `{"handle":null,"external":true,"name":"Guest","display_name":"Guest"}` {
			t.Fatalf("external from = %s", bExt)
		}
		internalNoHandle := deliveryBreadcrumbItem(domain.DeliveryItem{MessageID: 2, AuthorName: "Sys"})
		bInt, err := json.Marshal(internalNoHandle.Breadcrumb.From)
		if err != nil {
			t.Fatal(err)
		}
		if string(bInt) != `{"name":"Sys"}` {
			t.Fatalf("internal no-handle from = %s", bInt)
		}
	})
}
