package main

import (
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestImportedActionsTakeTheirFullName(t *testing.T) {
	t.Parallel()
	var spec tableSpec
	for _, s := range actionsTables() {
		if s.pgTable == "actions" {
			spec = s
		}
	}
	if spec.postRow == nil {
		t.Fatal("the actions table must rewrite former type names")
	}
	columns := []string{"type", "state", "result", "finished_at"}
	finished := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		typ, state string
		result     any
		wantType   string
		wantState  string
		wantResult any
		cancelled  bool
	}{
		"former finished": {"terminer", "faite", `{"a":1}`, domain.ActionTypeSessionTerminate, "done", `{"a":1}`, false},
		"former requested": {"lancement", "demandee", nil,
			domain.ActionTypeSessionSpawn, "cancelled", `{"reason":"former_action_type"}`, true},
		"former in progress": {"compacter", "en_cours", `{"a":1}`,
			domain.ActionTypeSessionCompact, "cancelled", `{"a":1,"reason":"former_action_type"}`, true},
		"former with a result that is no object": {"spawn", "requested", `[1]`,
			domain.ActionTypeSessionSpawn, "cancelled", `{"reason":"former_action_type"}`, true},
		"agora prefix requested": {"agora/host.session.spawn", "requested", nil,
			domain.ActionTypeSessionSpawn, "cancelled", `{"reason":"former_action_type"}`, true},
		"agora prefix finished": {"agora/session.terminate", "done", nil,
			domain.ActionTypeSessionTerminate, "done", nil, false},
		"full name": {domain.ActionTypeSessionSpawn, "requested", nil,
			domain.ActionTypeSessionSpawn, "requested", nil, false},
		"permission wait": {domain.ActionTypePermissionWait, "requested", nil,
			domain.ActionTypePermissionWait, "requested", nil, false},
	} {
		raw := []any{c.typ, c.state, c.result, nil}
		if !c.cancelled && c.wantState == "done" {
			raw[3] = finished.Format(time.RFC3339)
		}
		row, err := convertSQLiteRow(&migrateCtx{}, spec, columns, raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := map[string]any{}
		for i, col := range spec.columns {
			got[col.pgName] = row[i]
		}
		if got["type"] != c.wantType || got["state"] != c.wantState || got["result"] != c.wantResult {
			t.Errorf("%s: type=%v state=%v result=%v; want %s %s %v",
				name, got["type"], got["state"], got["result"], c.wantType, c.wantState, c.wantResult)
		}
		if c.cancelled && got["finished_at"] == nil {
			t.Errorf("%s: a cancelled action needs finished_at", name)
		}
	}
}
