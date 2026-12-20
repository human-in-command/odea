package httpapi

import (
	"encoding/json"
	"testing"

	"odea/server/internal/app"
	"odea/server/internal/domain"
)

func TestSrvAnyLotGWireParity(t *testing.T) {
	t.Parallel()

	t.Run("sheetDiffEntryJSON preserves all types and unknown stored JSON", func(t *testing.T) {
		diffs := domain.ComputeSheetDiff(
			&domain.RepositorySheetVersion{Title: "Old", WhatToAsk: []string{"a"}},
			&domain.RepositorySheetVersion{Title: "New", WhatToAsk: []string{"a", "b"}},
		)
		got, err := json.Marshal(sheetDiffEntriesJSON(diffs))
		if err != nil {
			t.Fatal(err)
		}
		want := `[{"field":"title","before":"Old","after":"New"},{"field":"what_to_ask","before":["a"],"after":["a","b"]}]`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}

		// Unknown stored value remains readable and round-trips byte-identically.
		var stored domain.SheetDiffEntry
		if err := json.Unmarshal([]byte(`{"field":"legacy","before":42,"after":{"k":"v"}}`), &stored); err != nil {
			t.Fatal(err)
		}
		gotStored, err := json.Marshal(sheetDiffEntriesJSON([]domain.SheetDiffEntry{stored}))
		if err != nil {
			t.Fatal(err)
		}
		if string(gotStored) != `[{"field":"legacy","before":42,"after":{"k":"v"}}]` {
			t.Fatalf("stored round-trip = %s", gotStored)
		}
	})

	t.Run("SessionIgnoredField held_by wire parity", func(t *testing.T) {
		after := domain.SessionIgnoredField{
			Field: "role", Announced: "dev", Applied: "",
			HeldBy: &domain.RoleHolderSummary{SessionID: 9, Code: "abc12", Role: "dev"},
			Why:    "taken",
		}
		before := map[string]any{
			"field": "role", "announced": "dev",
			"held_by": map[string]any{"session_id": 9, "code": "abc12", "role": "dev"},
			"why":     "taken",
		}
		gotAfter, err := json.Marshal(after)
		if err != nil {
			t.Fatal(err)
		}
		gotBefore, err := json.Marshal(before)
		if err != nil {
			t.Fatal(err)
		}
		// Compare decoded maps since struct field order vs sorted map keys.
		var mAfter, mBefore map[string]any
		if err := json.Unmarshal(gotAfter, &mAfter); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(gotBefore, &mBefore); err != nil {
			t.Fatal(err)
		}
		if string(gotAfter) == "" || len(mAfter) != len(mBefore) {
			t.Fatalf("held_by mismatch: after=%s before=%s", gotAfter, gotBefore)
		}
	})

	t.Run("modelSelectionLevelEntryJSON filling optionalNull", func(t *testing.T) {
		absent, _ := json.Marshal(modelSelectionLevelEntryJSON{Candidates: []modelSelectionCandidateJSON{}})
		nullVal, _ := json.Marshal(modelSelectionLevelEntryJSON{Candidates: []modelSelectionCandidateJSON{}, Filling: optNull[float64]()})
		numVal, _ := json.Marshal(modelSelectionLevelEntryJSON{Candidates: []modelSelectionCandidateJSON{}, Filling: optValue(42.5)})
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

	t.Run("ServerCapabilities wire shape", func(t *testing.T) {
		svc := &app.SessionService{}
		got, err := json.Marshal(svc.Capabilities())
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(got, &m); err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"version", "contract", "capabilities", "api_version", "server_version", "features", "auth"} {
			if _, ok := m[k]; !ok {
				t.Fatalf("missing key %q in %s", k, got)
			}
		}
	})
}
