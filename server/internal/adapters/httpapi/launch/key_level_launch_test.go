package launch_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
	"odea/shared/apiv3"
)

func TestLevelLaunchStartsOnAnAPIKeyThenFallsBackPG17(t *testing.T) {
	for _, tool := range []string{"pi", "opencode"} {
		t.Run(tool, func(t *testing.T) {
			harness := testserver.SetupLot1APGHarness(t)
			ctx := context.Background()
			declared := map[string]any{"installations": []map[string]any{
				{"tool": tool, "capabilities": map[string]any{
					"state": "confirmed",
					"accepted_access": []map[string]any{
						{"provider": "anthropic", "access_mode": "api_key", "delivery": "per_process_env"},
					},
				}},
				{"tool": "gemini", "provider": "google", "account_key": "google:plan", "capabilities": map[string]any{
					"state": "confirmed", "models": []string{"gemini-4-neon-high"},
				}},
			}}
			resp, raw := testhttp.RtJSON(t, harness.Srv, http.MethodPut, "/api/v3/connector/installations", declared, harness.MachHeaders)
			testhttp.AssertHTTPCode(t, resp, raw, http.StatusOK, "")
			var keyID int64
			if err := harness.Pool.QueryRow(ctx, `
				INSERT INTO tool_accounts (owner_user_id, provider, label, type, key, billing_tier, billing_tier_override,
					access_mode, credential_custody, credential_state)
				VALUES ($1, 'anthropic', 'Alice key', 'api', 'anthropic:odea:alice', 'paid', 'free', 'api_key', 'odea_managed', 'valid')
				RETURNING id
			`, harness.OwnerUserID).Scan(&keyID); err != nil {
				t.Fatalf("seed key account: %v", err)
			}
			if _, err := harness.Pool.Exec(ctx, `
				INSERT INTO installation_accounts (installation_id, tool_account_id, binding_origin, models, measured_at)
				SELECT id, $1, 'odea_managed', '["anthropic/claude-sonnet-5-6"]'::jsonb, NOW()
				FROM installations WHERE machine_id = $2 AND tool = $3
			`, keyID, harness.MachineID, tool); err != nil {
				t.Fatalf("bind key account: %v", err)
			}

			launch := func() apiv3.SpawnParameters {
				t.Helper()
				resp, raw := testhttp.RtJSON(t, harness.Srv, http.MethodPost, "/api/v3/ui/sessions/launch", map[string]any{
					"machine": "workstation", "level": "advanced", "role": "worker",
				}, harness.OpHeaders)
				if resp.StatusCode >= http.StatusMultipleChoices {
					t.Fatalf("launch status=%d body=%s", resp.StatusCode, raw)
				}
				var stored []byte
				if err := harness.Pool.QueryRow(ctx, `SELECT parameters FROM actions ORDER BY id DESC LIMIT 1`).Scan(&stored); err != nil {
					t.Fatal(err)
				}
				var params apiv3.SpawnParameters
				if err := json.Unmarshal(stored, &params); err != nil {
					t.Fatal(err)
				}
				return params
			}
			first := launch()
			if first.Tool != tool || first.ToolAccountID != keyID || first.Model == nil || *first.Model != "anthropic/claude-sonnet-5-6" {
				t.Fatalf("first launch = %+v, want the key on %s", first, tool)
			}
			resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodPost, "/api/v3/connector/out-of-credit",
				map[string]any{"provider": "anthropic", "window": "5h"}, harness.MachHeaders)
			testhttp.AssertHTTPCode(t, resp, raw, http.StatusOK, "")
			if next := launch(); next.Tool != "gemini" || next.ToolAccountID == keyID {
				t.Fatalf("launch after the refusal = %+v, want the other subscription", next)
			}
		})
	}
}
