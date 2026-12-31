package uiapitest

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"testing"
	"time"

	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
)

func TestKeyConsumptionEqualsUsageScreen(t *testing.T) {
	harness := testserver.SetupW3Harness(t)
	ctx := context.Background()
	get := func(path string, out any) {
		t.Helper()
		resp, raw := testhttp.RtJSON(t, harness.Srv, http.MethodGet, path, nil, harness.OpHeaders)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: status=%d body=%s", path, resp.StatusCode, raw)
		}
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("decode %s: %v", raw, err)
		}
	}
	addKey := func(label, key string) int64 {
		t.Helper()
		resp, raw := testhttp.RtJSON(t, harness.Srv, http.MethodPost, "/api/v3/ui/tool-accounts",
			map[string]any{"provider": "anthropic", "label": label, "api_key": key}, harness.OpHeaders)
		var out struct {
			AccountID int64 `json:"account_id"`
		}
		if err := json.Unmarshal(raw, &out); resp.StatusCode != http.StatusOK || err != nil || out.AccountID == 0 {
			t.Fatalf("add key: status=%d body=%s err=%v", resp.StatusCode, raw, err)
		}
		return out.AccountID
	}
	used, unused := addKey("Work", "test-key-0123456789"), addKey("Spare", "test-key-9876543210")

	for _, seed := range []struct {
		name, model string
		ages        []time.Duration
	}{
		{"priced-agent", "claude-sonnet-5-5", []time.Duration{0, 3 * 24 * time.Hour, 20 * 24 * time.Hour, 45 * 24 * time.Hour}},
		{"unpriced-agent", "mystery-model-9", []time.Duration{2 * 24 * time.Hour}},
	} {
		sessionID, _, _ := harness.DeclareSession(t, seed.name)
		if _, err := harness.Pool.Exec(ctx, `UPDATE sessions SET tool_account_id = $2, model = $3 WHERE id = $1`, sessionID, used, seed.model); err != nil {
			t.Fatalf("bind session: %v", err)
		}
		for _, age := range seed.ages {
			if _, err := harness.Pool.Exec(ctx, `
				INSERT INTO activity_minutes (session_id, minute, working_seconds, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, requests)
				VALUES ($1, date_trunc('minute', $2::timestamptz), 30, 12000, 3000, 500000, 15000, 7)
			`, sessionID, harness.Clk.Now().Add(-age)); err != nil {
				t.Fatalf("insert activity: %v", err)
			}
		}
	}

	type period struct {
		Period   string   `json:"period"`
		Tokens   int64    `json:"tokens"`
		CostUSD  *float64 `json:"cost_usd"`
		Unpriced []string `json:"unpriced_models"`
	}
	var quotas struct {
		Accounts []struct {
			ID          int64 `json:"id"`
			Consumption *struct {
				State   string   `json:"state"`
				Periods []period `json:"periods"`
			} `json:"consumption"`
		} `json:"tool_accounts"`
	}
	get("/api/v3/ui/quotas", &quotas)
	periods := map[string]period{}
	states := map[int64]string{}
	for _, account := range quotas.Accounts {
		if account.Consumption == nil {
			continue
		}
		states[account.ID] = account.Consumption.State
		if account.ID == used {
			for _, item := range account.Consumption.Periods {
				periods[item.Period] = item
			}
		}
	}
	if states[used] != "measured" || states[unused] != "never_used" || len(periods) != 3 {
		t.Fatalf("states = %v, periods = %+v", states, periods)
	}

	midnight := harness.Clk.Now().Truncate(24 * time.Hour).Format(time.RFC3339)
	for name, query := range map[string]string{"today": "from=" + midnight, "7d": "window=7d", "30d": "window=30d"} {
		var screen struct {
			Sessions []struct {
				CostUSD *float64 `json:"estimated_cost_usd"`
			} `json:"sessions"`
			Compare struct {
				Total struct {
					Input, Output int64
					CacheRead     int64 `json:"cache_read"`
					CacheWrite    int64 `json:"cache_write"`
				} `json:"total"`
			} `json:"compare"`
		}
		get(fmt.Sprintf("/api/v3/ui/usage?%s&tool_account_id=%d", query, used), &screen)
		var cost float64
		for _, session := range screen.Sessions {
			if session.CostUSD != nil {
				cost += *session.CostUSD
			}
		}
		total := screen.Compare.Total
		if tokens := total.Input + total.Output + total.CacheRead + total.CacheWrite; periods[name].Tokens != tokens {
			t.Fatalf("%s tokens = %d, Consumption screen %d", name, periods[name].Tokens, tokens)
		}
		if periods[name].CostUSD == nil || math.Abs(*periods[name].CostUSD-cost) > 1e-9 {
			t.Fatalf("%s cost = %v, Consumption screen %v", name, periods[name].CostUSD, cost)
		}
	}
	if got := periods["7d"].Unpriced; len(got) != 1 || got[0] != "mystery-model-9" {
		t.Fatalf("unpriced models = %v", got)
	}
}
