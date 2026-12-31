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
)

func TestToolAccountCredentialRoutes(t *testing.T) {
	const sample = "test-key-0123456789"
	harness := testserver.SetupW3Harness(t)
	ctx := context.Background()
	_, sessCode, _ := harness.DeclareSession(t, "key-agent")

	call := func(method, path string, body map[string]any, headers map[string]string, want int) []byte {
		t.Helper()
		var payload any
		if body != nil {
			payload = body
		}
		resp, raw := testhttp.RtJSON(t, harness.Srv, method, path, payload, headers)
		if resp.StatusCode != want {
			t.Fatalf("%s %s: status=%d body=%s, want %d", method, path, resp.StatusCode, raw, want)
		}
		if strings.Contains(string(raw), "test-key-") {
			t.Fatalf("%s %s: the answer shows the key: %s", method, path, raw)
		}
		return raw
	}
	type credential struct {
		AccountID   int64   `json:"account_id"`
		Custody     string  `json:"credential_custody"`
		State       string  `json:"credential_state"`
		Fingerprint *string `json:"credential_fingerprint"`
	}
	read := func(raw []byte) credential {
		t.Helper()
		var out credential
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("decode %s: %v", raw, err)
		}
		return out
	}

	const accounts = "/api/v3/ui/tool-accounts"
	created := read(call(http.MethodPost, accounts, map[string]any{"provider": "anthropic", "label": "Work", "api_key": sample}, harness.OpHeaders, http.StatusOK))
	if created.AccountID == 0 || created.Custody != "odea_managed" || created.State != "unverified" || created.Fingerprint == nil {
		t.Fatalf("created = %+v", created)
	}
	path := fmt.Sprintf("%s/%d/credential", accounts, created.AccountID)
	replaced := read(call(http.MethodPut, path, map[string]any{"api_key": sample + "-next"}, harness.OpHeaders, http.StatusOK))
	if replaced.AccountID != created.AccountID || replaced.Fingerprint == nil || *replaced.Fingerprint == *created.Fingerprint {
		t.Fatalf("replaced = %+v, created = %+v", replaced, created)
	}

	for _, body := range []map[string]any{{}, {"api_key": ""}, {"api_key": 12}, {"api_key": "test-key- with spaces"}} {
		call(http.MethodPut, path, body, harness.OpHeaders, http.StatusUnprocessableEntity)
	}
	call(http.MethodPost, accounts, map[string]any{"provider": "cursor", "label": "Work", "api_key": sample}, harness.OpHeaders, http.StatusUnprocessableEntity)
	call(http.MethodPost, accounts, map[string]any{"provider": "anthropic", "label": sample, "api_key": sample}, harness.OpHeaders, http.StatusUnprocessableEntity)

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
		foreign := fmt.Sprintf("%s/%d/credential", accounts, accountID)
		call(http.MethodPut, foreign, map[string]any{"api_key": sample}, harness.OpHeaders, http.StatusNotFound)
		call(http.MethodDelete, foreign, nil, harness.OpHeaders, http.StatusNotFound)
	}
	if resp, raw := testhttp.RtJSON(t, harness.Srv, http.MethodPut, path, map[string]any{"api_key": sample}, harness.SessionHeaders(sessCode)); resp.StatusCode < 400 || resp.StatusCode >= 500 {
		t.Fatalf("an agent session: status=%d body=%s, want 4xx", resp.StatusCode, raw)
	}

	for _, listing := range []string{"/api/v3/ui/quotas", accounts, "/api/v3/machines"} {
		call(http.MethodGet, listing, nil, harness.OpHeaders, http.StatusOK)
	}
	removed := read(call(http.MethodDelete, path, nil, harness.OpHeaders, http.StatusOK))
	if removed.Custody != "odea_managed" || removed.State != "absent" || removed.Fingerprint != nil {
		t.Fatalf("removed = %+v", removed)
	}
	var stored int
	if err := harness.Pool.QueryRow(ctx, `SELECT count(*) FROM tool_account_credentials`).Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("%d keys left, %v", stored, err)
	}
}
