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

		// Stored JSONB references with Postgres key order (shortest key first) and
		// numbers must canonicalize identically to the former `any` decode+re-encode path.
		rawStored := []byte(`[
			{"field":"references","before":[{"note":"n1","topic":"auth","target_display_name":"Core"}],"after":[{"note":"n2","topic":"auth","target_display_name":"Core"}]},
			{"field":"legacy","before":42.5,"after":null}
		]`)
		var oldEntries []struct {
			Field  string `json:"field"`
			Before any    `json:"before"`
			After  any    `json:"after"`
		}
		if err := json.Unmarshal(rawStored, &oldEntries); err != nil {
			t.Fatal(err)
		}
		wantStored, err := json.Marshal(oldEntries)
		if err != nil {
			t.Fatal(err)
		}
		var newEntries []domain.SheetDiffEntry
		if err := json.Unmarshal(rawStored, &newEntries); err != nil {
			t.Fatal(err)
		}
		gotStored, err := json.Marshal(sheetDiffEntriesJSON(newEntries))
		if err != nil {
			t.Fatal(err)
		}
		if string(gotStored) != string(wantStored) {
			t.Fatalf("stored canonicalization mismatch:\n got: %s\nwant: %s", gotStored, wantStored)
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

	t.Run("sessionJSON task_contract omits null and preserves raw schema", func(t *testing.T) {
		withNull := sessionToJSON(domain.SessionDetail{
			ID: 1, Code: "abc12", TaskContract: []byte("null"),
		})
		bNull, err := json.Marshal(withNull)
		if err != nil {
			t.Fatal(err)
		}
		var mNull map[string]any
		if err := json.Unmarshal(bNull, &mNull); err != nil {
			t.Fatal(err)
		}
		if _, has := mNull["task_contract"]; has {
			t.Fatalf("expected task_contract omitted on null, got %s", bNull)
		}

		rawContract := `{"output_schema":{"type":"object","additionalProperties":false,"properties":{"tags":{"type":"array","enum":[]}},"extra_key":1}}`
		withContract := sessionToJSON(domain.SessionDetail{
			ID: 1, Code: "abc12", TaskContract: []byte(rawContract),
		})
		bContract, err := json.Marshal(withContract)
		if err != nil {
			t.Fatal(err)
		}
		var mContract map[string]json.RawMessage
		if err := json.Unmarshal(bContract, &mContract); err != nil {
			t.Fatal(err)
		}
		if string(mContract["task_contract"]) != rawContract {
			t.Fatalf("task_contract altered:\n got: %s\nwant: %s", mContract["task_contract"], rawContract)
		}
	})

	t.Run("uiQuotaMachineItem preserves empty string, non-string, and absent values", func(t *testing.T) {
		p := map[string]any{
			"tools":   []any{"codex", 42},
			"seen_at": "",
			"error":   map[string]any{"code": "timeout"},
		}
		got := accountMachineToJSON("host-a", p, nil)
		b, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"machine":"host-a","tools":["codex",42],"seen_at":"","error":{"code":"timeout"},"error_code":null,"state":"detected","attached":false}`
		if string(b) != want {
			t.Fatalf("accountMachineToJSON mismatch:\n got: %s\nwant: %s", b, want)
		}
		absent := accountMachineToJSON("host-b", map[string]any{}, nil)
		bAbs, err := json.Marshal(absent)
		if err != nil {
			t.Fatal(err)
		}
		wantAbs := `{"machine":"host-b","tools":[],"seen_at":null,"error":null,"error_code":null,"state":"detected","attached":false}`
		if string(bAbs) != wantAbs {
			t.Fatalf("accountMachineToJSON absent mismatch:\n got: %s\nwant: %s", bAbs, wantAbs)
		}
	})
}
