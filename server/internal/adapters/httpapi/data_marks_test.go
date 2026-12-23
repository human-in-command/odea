package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
)

// The owner sets and lifts the data marks; an agent never does.
func TestDataMarksIntegration(t *testing.T) {
	h := testserver.SetupW3Harness(t)
	ctx := context.Background()
	_, sessCode, _ := h.DeclareSession(t, "marks-agent")

	var ownerID, accountID int64
	if err := h.Pool.QueryRow(ctx, `SELECT owner_user_id FROM machines ORDER BY id LIMIT 1`).Scan(&ownerID); err != nil {
		t.Fatalf("find the owner: %v", err)
	}
	if err := h.Pool.QueryRow(ctx, `
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, key)
		VALUES ($1, 'cursor', 'Cursor', 'subscription', 'cursor:marks') RETURNING id`, ownerID).Scan(&accountID); err != nil {
		t.Fatalf("seed tool account: %v", err)
	}
	marksPath := fmt.Sprintf("/api/v3/ui/tool-accounts/%d/marks", accountID)
	for _, tc := range []struct {
		body       map[string]any
		zdr        string
		supervised bool
	}{
		{map[string]any{"zdr": "yes"}, "yes", false},
		{map[string]any{"supervised": true}, "yes", true},
		{map[string]any{"zdr": "no"}, "no", true},
		{map[string]any{"zdr": "no", "supervised": false}, "no", false},
	} {
		resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, marksPath, tc.body, h.OpHeaders)
		var out struct {
			ZDR        string `json:"zdr"`
			Supervised bool   `json:"supervised"`
		}
		_ = json.Unmarshal(raw, &out)
		if resp.StatusCode != http.StatusOK || out.ZDR != tc.zdr || out.Supervised != tc.supervised {
			t.Fatalf("%v: status=%d body=%s, want zdr=%s supervised=%v", tc.body, resp.StatusCode, raw, tc.zdr, tc.supervised)
		}
	}
	for _, body := range []map[string]any{{}, {"zdr": "maybe"}, {"zdr": "unknown"}} {
		if resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, marksPath, body, h.OpHeaders); resp.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("%v: status=%d body=%s, want 422", body, resp.StatusCode, raw)
		}
	}
	if resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, marksPath, map[string]any{"zdr": "yes"}, h.SessionHeaders(sessCode)); resp.StatusCode < 400 || resp.StatusCode >= 500 {
		t.Fatalf("agent session: status=%d body=%s, want 4xx", resp.StatusCode, raw)
	}
	if resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/ui/tool-accounts/999999/marks", map[string]any{"zdr": "yes"}, h.OpHeaders); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown account: status=%d body=%s, want 404", resp.StatusCode, raw)
	}

	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/ui/projects", map[string]any{"display_name": "Client Site"}, h.OpHeaders)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create project: status=%d body=%s", resp.StatusCode, raw)
	}
	var project struct {
		ID           int64 `json:"id"`
		ClientZDR    bool  `json:"client_zdr"`
		NoSupervised bool  `json:"no_supervised"`
	}
	if err := json.Unmarshal(raw, &project); err != nil || project.ClientZDR || !project.NoSupervised {
		t.Fatalf("new project = %s (err=%v), want it closed to supervised subscriptions only", raw, err)
	}
	projectPath := fmt.Sprintf("/api/v3/ui/projects/%d/client-zdr", project.ID)
	for _, want := range []bool{true, false} {
		resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPut, projectPath, map[string]any{"client_zdr": want}, h.OpHeaders)
		_ = json.Unmarshal(raw, &project)
		if resp.StatusCode != http.StatusOK || project.ClientZDR != want {
			t.Fatalf("client_zdr=%v: status=%d body=%s", want, resp.StatusCode, raw)
		}
	}
	if resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPut, projectPath, map[string]any{"client_zdr": true}, h.SessionHeaders(sessCode)); resp.StatusCode < 400 || resp.StatusCode >= 500 {
		t.Fatalf("agent session: status=%d body=%s, want 4xx", resp.StatusCode, raw)
	}

	closedPath := fmt.Sprintf("/api/v3/ui/projects/%d/no-supervised", project.ID)
	for _, want := range []bool{true, false} {
		resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPut, closedPath, map[string]any{"no_supervised": want}, h.OpHeaders)
		_ = json.Unmarshal(raw, &project)
		if resp.StatusCode != http.StatusOK || project.NoSupervised != want {
			t.Fatalf("no_supervised=%v: status=%d body=%s", want, resp.StatusCode, raw)
		}
	}
	if resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPut, closedPath, map[string]any{}, h.OpHeaders); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("no value: status=%d body=%s, want 422", resp.StatusCode, raw)
	}
	if resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPut, closedPath, map[string]any{"no_supervised": true}, h.SessionHeaders(sessCode)); resp.StatusCode < 400 || resp.StatusCode >= 500 {
		t.Fatalf("agent session: status=%d body=%s, want 4xx", resp.StatusCode, raw)
	}
}
