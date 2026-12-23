package uiapitest

import (
	"encoding/json"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionhttp "odea/server/internal/adapters/httpapi/session"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestSrvAnyLotGWireParity(t *testing.T) {
	t.Parallel()

	t.Run("sheetDiffEntryJSON preserves all types and unknown stored JSON", func(t *testing.T) {
		diffs := domain.ComputeSheetDiff(
			&domain.RepositorySheetVersion{Title: "Old", WhatToAsk: []string{"a"}},
			&domain.RepositorySheetVersion{Title: "New", WhatToAsk: []string{"a", "b"}},
		)
		got, err := json.Marshal(httpx.SheetDiffEntriesJSON(diffs))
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
		gotStored, err := json.Marshal(httpx.SheetDiffEntriesJSON(newEntries))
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
		gotAfter, err := json.Marshal(after.HeldBy)
		if err != nil {
			t.Fatal(err)
		}
		gotBefore, err := json.Marshal(map[string]any{"session_id": 9, "code": "abc12", "role": "dev"})
		if err != nil {
			t.Fatal(err)
		}
		if string(gotAfter) != string(gotBefore) {
			t.Fatalf("held_by raw bytes mismatch:\n got: %s\nwant: %s", gotAfter, gotBefore)
		}
	})

	t.Run("ServerCapabilities raw bytes match former map", func(t *testing.T) {
		svc := &sessionapp.Service{}
		got, err := json.Marshal(svc.Capabilities())
		if err != nil {
			t.Fatal(err)
		}
		caps := svc.Capabilities().Capabilities
		want, err := json.Marshal(map[string]any{
			"version":        2,
			"contract":       1,
			"capabilities":   caps,
			"api_version":    "v3",
			"server_version": "dev",
			"features": map[string]bool{
				"enrollment": true,
				"sessions":   true,
				"welcome":    true,
				"machines":   true,
				"metrics":    true,
			},
			"auth": []string{
				"machine_token",
				"session_header",
				"interface_cookie",
				"gateway_token",
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Fatalf("ServerCapabilities raw bytes mismatch:\n got: %s\nwant: %s", got, want)
		}
	})

	t.Run("sessionJSON task_contract omits null and preserves raw schema", func(t *testing.T) {
		withNull := sessionhttp.SessionToJSON(domain.SessionDetail{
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
		withContract := sessionhttp.SessionToJSON(domain.SessionDetail{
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
		p, _ := domain.ReadAccountMachine([]byte(`{"tools":["codex",42],"seen_at":"","error":{"code":"timeout"}}`))
		got := httpx.AccountMachineToJSON("host-a", p, apiv3.Capabilities{})
		b, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"machine":"host-a","tools":["codex",42],"seen_at":"","error":{"code":"timeout"},"error_code":null,"state":"detected","attached":false}`
		if string(b) != want {
			t.Fatalf("accountMachineToJSON mismatch:\n got: %s\nwant: %s", b, want)
		}
		absent := httpx.AccountMachineToJSON("host-b", apiv3.AccountMachine{}, apiv3.Capabilities{})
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
