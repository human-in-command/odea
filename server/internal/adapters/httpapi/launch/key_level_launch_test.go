package launch_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
	"odea/shared/apiv3"
)

func TestLevelLaunchStartsOnAnAPIKeyThenFallsBackPG17(t *testing.T) {
	for _, run := range []struct{ tool, price string }{{"pi", "free"}, {"opencode", "free"}, {"pi", "paid"}, {"opencode", "paid"}} {
		tool, price := run.tool, run.price
		t.Run(tool+" "+price, func(t *testing.T) {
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
				VALUES ($1, 'anthropic', 'Alice key', 'api', 'anthropic:odea:alice', 'paid', $2, 'api_key', 'odea_managed', 'valid')
				RETURNING id
			`, harness.OwnerUserID, price).Scan(&keyID); err != nil {
				t.Fatalf("seed key account: %v", err)
			}
			if _, err := harness.Pool.Exec(ctx, `
				INSERT INTO installation_accounts (installation_id, tool_account_id, binding_origin, models, measured_at)
				SELECT id, $1, 'odea_managed', '["anthropic/claude-sonnet-5-6"]'::jsonb, NOW()
				FROM installations WHERE machine_id = $2 AND tool = $3
			`, keyID, harness.MachineID, tool); err != nil {
				t.Fatalf("bind key account: %v", err)
			}

			var actionID int64
			launch := func(named string) apiv3.SpawnParameters {
				t.Helper()
				body := map[string]any{"machine": "workstation", "level": "advanced", "role": "worker"}
				if named != "" {
					body["tool"] = named
				}
				resp, raw := testhttp.RtJSON(t, harness.Srv, http.MethodPost, "/api/v3/ui/sessions/launch", body, harness.OpHeaders)
				if resp.StatusCode >= http.StatusMultipleChoices {
					t.Fatalf("launch status=%d body=%s", resp.StatusCode, raw)
				}
				var stored []byte
				if err := harness.Pool.QueryRow(ctx, `SELECT id, parameters FROM actions ORDER BY id DESC LIMIT 1`).Scan(&actionID, &stored); err != nil {
					t.Fatal(err)
				}
				var params apiv3.SpawnParameters
				if err := json.Unmarshal(stored, &params); err != nil {
					t.Fatal(err)
				}
				return params
			}
			named := ""
			if price == "paid" {
				named = tool
			}
			first := launch(named)
			if first.Tool != tool || first.ToolAccountID != keyID || first.Model == nil || *first.Model != "anthropic/claude-sonnet-5-6" {
				t.Fatalf("first launch = %+v (model %v, fallback %+v), want the key on %s", first, shown(first.Model), first.LevelFallback, tool)
			}
			resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodPost, "/api/v3/connector/out-of-credit",
				map[string]any{"provider": "anthropic", "window": "5h", "resumes_at": time.Now().Add(time.Hour).UTC()}, harness.MachHeaders)
			testhttp.AssertHTTPCode(t, resp, raw, http.StatusOK, "")
			if next := launch(""); next.Tool != "gemini" || next.ToolAccountID == keyID {
				t.Fatalf("launch after the refusal = %+v, want the other subscription", next)
			}

			if _, err := harness.Pool.Exec(ctx, `
				UPDATE tool_accounts SET capabilities = jsonb_set(capabilities, '{backoff,until}',
					to_jsonb(to_char((NOW() - INTERVAL '1 minute') AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')))
				WHERE id = $1
			`, keyID); err != nil {
				t.Fatalf("end the pause: %v", err)
			}
			if _, err := harness.Pool.Exec(ctx, `DELETE FROM quotas WHERE tool_account_id = $1`, keyID); err != nil {
				t.Fatalf("end the refused window: %v", err)
			}
			if again := launch(tool); again.ToolAccountID != keyID {
				t.Fatalf("launch after the pause = %+v (model %v, fallback %+v), want the key again", again, shown(again.Model), again.LevelFallback)
			}
			resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodPost, fmt.Sprintf("/api/v3/connector/actions/%d/result", actionID),
				map[string]any{"status": "done"}, harness.MachHeaders)
			testhttp.AssertHTTPCode(t, resp, raw, http.StatusOK, "")
			var paused bool
			var kept string
			if err := harness.Pool.QueryRow(ctx, `
				SELECT COALESCE(capabilities ? 'backoff', FALSE), billing_tier_override FROM tool_accounts WHERE id = $1
			`, keyID).Scan(&paused, &kept); err != nil {
				t.Fatal(err)
			}
			if paused || kept != price {
				t.Fatalf("after the success: paused = %v, price = %q", paused, kept)
			}
		})
	}
}

func shown(model *string) string {
	if model == nil {
		return "none"
	}
	return *model
}
