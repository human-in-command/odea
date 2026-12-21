package providers

import (
	"odea/connector/internal/contract"
	"testing"
)

// Expected values recorded once with agora_fournisseurs.py.
func TestPureReads(t *testing.T) {
	key := "account-provider:coding-plan:account:zai-individual-coding-plan:account:"
	if ZaiAccountID([]string{key + "AbC%2Dx:api-key", "autre"}) != "abc-x" ||
		ZaiAccountID([]string{key + "a:api-key", key + "b:api-key"}) != "" || ZaiAccountID(nil) != "" {
		t.Error("id_compte_zai")
	}
	a := []byte(`{"five_hour": {"utilization": 12, "resets_at": "x"}, "seven_day": {"utilization": true}}`)
	f := AnthropicWindows(a)
	if len(f) != 1 || f[0].Window != "5h" || f[0].Utilization != 12 || f[0].ResetAt != "x" {
		t.Errorf("%+v", f)
	}
	z := &ZaiQuotaSnapshot{
		Source: "api",
		Limits: map[string]*ZaiLimit{"week": {Percent: 3.5}},
	}
	fz, fiab := ZaiWindows(z)
	if len(fz) != 1 || fz[0].Window != "week" || fz[0].Utilization != 3.5 || fz[0].ResetAt != "" || fiab != "" {
		t.Errorf("%+v %q", fz, fiab)
	}
	if _, fiab := ZaiWindows(&ZaiQuotaSnapshot{Limits: map[string]*ZaiLimit{}}); fiab != contract.Assumed {
		t.Errorf("estimation locale : %q", fiab)
	}
	// Silent API -> no window, the reason is the returned error.
	silentOne := &ZaiQuotaSnapshot{Errors: []string{"API quota : HTTP 503"}}
	if fen, _ := ZaiWindows(silentOne); len(fen) != 0 {
		t.Errorf("API muette : %+v", fen)
	}
	if r := ZaiNoWindowReason(silentOne); r != "Z.ai: no measurement (API quota : HTTP 503)" {
		t.Errorf("raison : %q", r)
	}
	if r := ZaiNoWindowReason(&ZaiQuotaSnapshot{}); r != "Z.ai: no readable window" {
		t.Errorf("raison sans erreur : %q", r)
	}
}

func TestAnthropicLimitsAndFallback(t *testing.T) {
	// Structured `limits` array with weekly_all and scoped Fable limit, null five_hour.
	body := []byte(`{
		"five_hour": null,
		"seven_day": {"utilization": 74.0, "resets_at": "2026-12-03T05:00:00Z"},
		"limits": [
			{"kind": "weekly_all", "group": "weekly", "percent": 74, "resets_at": "2026-12-03T05:00:00Z", "scope": null},
			{"kind": "weekly_scoped", "group": "weekly", "percent": 35, "resets_at": "2026-12-03T05:00:00Z", "scope": {"model": {"id": null, "display_name": "Fable"}}}
		]
	}`)
	got := AnthropicWindows(body)
	if len(got) != 2 {
		t.Fatalf("expected 2 windows, got %+v", got)
	}
	if got[0].Scope != "" || got[0].Window != "week" || got[0].Utilization != 74 || got[0].ResetAt != "2026-12-03T05:00:00Z" {
		t.Errorf("weekly_all mismatch: %+v", got[0])
	}
	if got[1].Scope != "fable" || got[1].Window != "week" || got[1].Utilization != 35 {
		t.Errorf("fable mismatch: %+v", got[1])
	}

	// Fallback when `limits` is absent.
	legacy := []byte(`{
		"seven_day": {"utilization": 50, "resets_at": "2026-12-03T05:00:00Z"},
		"seven_day_opus": {"utilization": 20, "resets_at": "2026-12-03T05:00:00Z"}
	}`)
	gotLegacy := AnthropicWindows(legacy)
	if len(gotLegacy) != 2 || gotLegacy[0].Scope != "" || gotLegacy[1].Scope != "opus" {
		t.Fatalf("legacy fallback mismatch: %+v", gotLegacy)
	}
}

func TestAnthropicWindowsEdgeCases(t *testing.T) {
	// Zero utilization is valid; string/negative/null/missing utilization is ignored;
	// false/0/null resets_at becomes empty, numeric resets_at becomes string.
	edge := []byte(`{
		"five_hour": {"utilization": 0, "resets_at": null},
		"limits": [
			{"kind": "weekly_all", "group": "weekly", "percent": "50", "resets_at": "2026-12-03T05:00:00Z"},
			{"kind": "weekly_all", "group": "weekly", "percent": -1, "resets_at": "2026-12-03T05:00:00Z"},
			{"kind": "weekly_scoped", "group": "weekly", "percent": 25, "scope": "invalid"},
			{"kind": "weekly_scoped", "group": "weekly", "percent": 25, "scope": {"model": null}}
		],
		"seven_day": {"utilization": "74", "resets_at": 123},
		"seven_day_opus": {"utilization": 10, "resets_at": 123, "unknown_field": true},
		"seven_day_sonnet": {"utilization": null, "resets_at": false}
	}`)
	got := AnthropicWindows(edge)
	if len(got) != 2 {
		t.Fatalf("expected 2 windows, got %+v", got)
	}
	if got[0].Window != "5h" || got[0].Utilization != 0 || got[0].ResetAt != "" {
		t.Errorf("five_hour mismatch: %+v", got[0])
	}
	if got[1].Scope != "opus" || got[1].Window != "week" || got[1].Utilization != 10 || got[1].ResetAt != "123" {
		t.Errorf("seven_day_opus fallback mismatch: %+v", got[1])
	}

	// Non-list `limits` must not break five_hour or seven_day fallback;
	// `{}` / `[]` resets_at yields "", and `true` yields "True".
	nonList := []byte(`{
		"five_hour": {"utilization": 22, "resets_at": {}},
		"limits": "unexpected-string",
		"seven_day": {"utilization": 44, "resets_at": []},
		"seven_day_opus": {"utilization": 5, "resets_at": true}
	}`)
	gotNonList := AnthropicWindows(nonList)
	if len(gotNonList) != 3 {
		t.Fatalf("expected 3 windows with non-list limits, got %+v", gotNonList)
	}
	if gotNonList[0].ResetAt != "" || gotNonList[1].ResetAt != "" || gotNonList[2].ResetAt != "True" {
		t.Errorf("reset_at mismatch: %+v", gotNonList)
	}
}
