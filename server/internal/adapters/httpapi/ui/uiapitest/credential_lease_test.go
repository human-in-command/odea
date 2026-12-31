package uiapitest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
	"odea/shared/apiv3"
)

func TestCredentialLeaseFromStoreToProbe(t *testing.T) {
	const sample = "test-key-0123456789"
	harness := testserver.SetupW3Harness(t)
	ctx := context.Background()
	call := func(method, path string, body map[string]any, headers map[string]string, want int) (http.Header, []byte) {
		t.Helper()
		var payload any
		if body != nil {
			payload = body
		}
		resp, raw := testhttp.RtJSON(t, harness.Srv, method, path, payload, headers)
		if resp.StatusCode != want {
			t.Fatalf("%s %s: status=%d body=%s, want %d", method, path, resp.StatusCode, raw, want)
		}
		return resp.Header, raw
	}
	if _, err := harness.Pool.Exec(ctx, `UPDATE machine_tokens SET last_used_at = $1 WHERE machine_id = $2`, harness.Clk.Now(), harness.MachineID); err != nil {
		t.Fatal(err)
	}
	_, raw := call(http.MethodPost, "/api/v3/ui/tool-accounts", map[string]any{"provider": "anthropic", "label": "Work", "api_key": sample}, harness.OpHeaders, http.StatusOK)
	var created struct {
		AccountID   int64  `json:"account_id"`
		Fingerprint string `json:"credential_fingerprint"`
	}
	if err := json.Unmarshal(raw, &created); err != nil {
		t.Fatal(err)
	}

	_, raw = call(http.MethodGet, "/api/v3/connector/config", nil, harness.MachHeaders, http.StatusOK)
	var config apiv3.ConnectorConfigResponse
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	if len(config.ManagedAccounts) != 1 || config.ManagedAccounts[0].ToolAccountID != created.AccountID || strings.Contains(string(raw), sample) {
		t.Fatalf("managed accounts = %+v", config.ManagedAccounts)
	}

	_, raw = call(http.MethodGet, "/api/v3/connector/actions?wait=0", nil, harness.MachHeaders, http.StatusOK)
	var claimed apiv3.ConnectorActionsResponse
	if err := json.Unmarshal(raw, &claimed); err != nil {
		t.Fatal(err)
	}
	if len(claimed.Actions) != 1 || claimed.Actions[0].Type != apiv3.ActionAccountCredentialProbe || strings.Contains(string(raw), sample) {
		t.Fatalf("claimed = %s, want one probe without the key", raw)
	}
	probeID := claimed.Actions[0].ID

	lease := fmt.Sprintf("/api/v3/connector/tool-accounts/%d/credential-lease", created.AccountID)
	probe := map[string]any{"purpose": "probe", "action_id": probeID}
	header, raw := call(http.MethodPost, lease, probe, harness.MachHeaders, http.StatusOK)
	var leased apiv3.CredentialLeaseResponse
	if err := json.Unmarshal(raw, &leased); err != nil {
		t.Fatal(err)
	}
	if leased.Credential != sample || leased.Fingerprint != created.Fingerprint || header.Get("Cache-Control") != "no-store" {
		t.Fatalf("lease: fingerprint %q, cache %q", leased.Fingerprint, header.Get("Cache-Control"))
	}

	for name, body := range map[string]map[string]any{
		"launch without a launch": {"purpose": "launch", "action_id": probeID, "tool": "pi"},
		"wake without a session":  {"purpose": "wake", "session_id": 999999, "tool": "pi"},
		"reading without a slot":  {"purpose": "quota_read"},
	} {
		if _, raw := call(http.MethodPost, lease, body, harness.MachHeaders, http.StatusConflict); strings.Contains(string(raw), sample) {
			t.Errorf("%s: the refusal shows the key", name)
		}
	}
	call(http.MethodPost, lease, map[string]any{"purpose": "read"}, harness.MachHeaders, http.StatusUnprocessableEntity)

	var strangerAccountID int64
	if err := harness.Pool.QueryRow(ctx, `
		WITH stranger AS (
			INSERT INTO users (login, display_name, email) VALUES ('stranger', 'Stranger', 'stranger@example.test') RETURNING id
		)
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, key)
		SELECT id, 'anthropic', 'Theirs', 'api', 'anthropic:api:0011' FROM stranger RETURNING id
	`).Scan(&strangerAccountID); err != nil {
		t.Fatalf("seed another owner: %v", err)
	}
	for _, accountID := range []int64{strangerAccountID, 999999} {
		call(http.MethodPost, fmt.Sprintf("/api/v3/connector/tool-accounts/%d/credential-lease", accountID), probe, harness.MachHeaders, http.StatusNotFound)
	}
	if resp, _ := testhttp.RtJSON(t, harness.Srv, http.MethodPost, lease, probe, harness.OpHeaders); resp.StatusCode < 400 || resp.StatusCode >= 500 {
		t.Fatalf("a person asking for a lease: %d, want 4xx", resp.StatusCode)
	}

	call(http.MethodPost, fmt.Sprintf("/api/v3/connector/actions/%d/result", probeID), map[string]any{
		"status": "done", "detail": "key accepted by the provider",
		"data": map[string]any{"status": "valid", "fingerprint": leased.Fingerprint, "detail": "key accepted by the provider"},
	}, harness.MachHeaders, http.StatusOK)
	if valid := harness.Count(t, `SELECT count(*) FROM tool_accounts WHERE id = $1 AND credential_state = 'valid'`, created.AccountID); valid != 1 {
		t.Error("the probe did not confirm the key")
	}
	call(http.MethodPost, lease, probe, harness.MachHeaders, http.StatusConflict)
	if leaked := harness.Count(t, `SELECT count(*) FROM actions WHERE parameters::text LIKE '%test-key-%' OR result::text LIKE '%test-key-%'`); leaked != 0 {
		t.Errorf("%d actions hold the key", leaked)
	}
}
