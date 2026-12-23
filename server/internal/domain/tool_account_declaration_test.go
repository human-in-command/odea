package domain

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestMergeToolAccountDeclarationFreshAccount(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	present := map[string]json.RawMessage{
		"odea/account.quota.read": json.RawMessage(`{"via": "oauth", "reliability": "official"}`),
	}
	missing := map[string]json.RawMessage{}

	got := MergeToolAccountDeclaration(nil, ToolAccountDeclaration{
		Machine:       "host-a",
		Key:           "anthropic:org1:acc1",
		ProviderLabel: "Anthropic",
		Plan:          "max",
		Tools:         []string{"claude-code", " claude-code ", ""},
		State:         "confirmed",
		Contract:      json.RawMessage(`"agora/capabilities/v1"`),
		Present:       present,
		Missing:       missing,
	}, now)

	var doc map[string]any
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("unmarshal merged capabilities: %v", err)
	}
	if doc["provider_label"] != "Anthropic" {
		t.Fatalf("provider_label = %v, want Anthropic", doc["provider_label"])
	}
	if doc["plan"] != "max" {
		t.Fatalf("plan = %v, want max", doc["plan"])
	}
	if doc["contract"] != "agora/capabilities/v1" {
		t.Fatalf("contract = %v, want agora/capabilities/v1", doc["contract"])
	}
	if _, ok := doc["present"].(map[string]any)["odea/account.quota.read"]; !ok {
		t.Fatalf("present missing quota capability: %v", doc["present"])
	}
	if m, ok := doc["missing"].(map[string]any); !ok || len(m) != 0 {
		t.Fatalf("missing = %v, want empty map", doc["missing"])
	}

	machines, ok := doc["machines"].(map[string]any)
	if !ok || len(machines) != 1 {
		t.Fatalf("machines = %v, want 1 entry", doc["machines"])
	}
	entry := machines["host-a"].(map[string]any)
	if entry["key"] != "anthropic:org1:acc1" {
		t.Fatalf("key = %v, want anthropic:org1:acc1", entry["key"])
	}
	if !reflect.DeepEqual(entry["tools"], []any{"claude-code"}) {
		t.Fatalf("tools = %v, want [claude-code]", entry["tools"])
	}
	if entry["state"] != "confirmed" {
		t.Fatalf("state = %v, want confirmed", entry["state"])
	}
	if entry["seen_at"] != now.Format(time.RFC3339Nano) {
		t.Fatalf("seen_at = %v, want %s", entry["seen_at"], now.Format(time.RFC3339Nano))
	}
	if _, hasErr := entry["error"]; hasErr {
		t.Fatalf("expected error key to be omitted when empty, got %v", entry["error"])
	}
}

func TestMergeToolAccountDeclarationPreservesOtherMachinesAndBackoff(t *testing.T) {
	t1 := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(5 * time.Minute)

	existing := []byte(`{
		"provider_label": "Anthropic",
		"plan": "max",
		"main": "host-a",
		"backoff": {"n": 2, "until": "2026-12-13T10:20:00Z"},
		"machines": {
			"host-a": {
				"key": "anthropic:org1:acc1",
				"tools": ["claude-code"],
				"state": "confirmed",
				"seen_at": "2026-12-13T10:00:00Z"
			}
		}
	}`)

	got := MergeToolAccountDeclaration(existing, ToolAccountDeclaration{
		Machine:  "host-b",
		Key:      "anthropic:org1:acc1",
		Tools:    []string{"claude-code", "opencode"},
		State:    "detected",
		Error:    "rate limited (429)",
		Deferred: false,
	}, t2)

	var doc map[string]any
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if doc["plan"] != "max" {
		t.Fatalf("existing plan lost: %v", doc["plan"])
	}
	if doc["main"] != "host-a" {
		t.Fatalf("existing main lost: %v", doc["main"])
	}
	backoff, ok := doc["backoff"].(map[string]any)
	if !ok || backoff["until"] != "2026-12-13T10:20:00Z" {
		t.Fatalf("backoff lost: %v", doc["backoff"])
	}

	machines := doc["machines"].(map[string]any)
	if len(machines) != 2 {
		t.Fatalf("expected 2 machines, got %v", machines)
	}
	hostA := machines["host-a"].(map[string]any)
	if hostA["seen_at"] != "2026-12-13T10:00:00Z" {
		t.Fatalf("host-a entry mutated: %v", hostA)
	}
	hostB := machines["host-b"].(map[string]any)
	if hostB["error"] != "rate limited (429)" {
		t.Fatalf("host-b error = %v, want rate limited (429)", hostB["error"])
	}
	if hostB["seen_at"] != t2.Format(time.RFC3339Nano) {
		t.Fatalf("host-b seen_at = %v, want %s", hostB["seen_at"], t2.Format(time.RFC3339Nano))
	}
}

func TestMergeToolAccountDeclarationDeferredKeepsErrorAndNonDeferredClearsIt(t *testing.T) {
	t1 := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Minute)
	t3 := t1.Add(2 * time.Minute)

	first := MergeToolAccountDeclaration(nil, ToolAccountDeclaration{
		Machine:      "host-a",
		Key:          "xai:acc1",
		Plan:         "pro",
		Tools:        []string{"grok-build"},
		State:        "confirmed",
		Error:        "temporary failure (429)",
		ErrorCode:    "rate_limited",
		Missing:      map[string]json.RawMessage{"odea/account.quota.read": json.RawMessage(`"rate limited"`)},
		MissingCodes: map[string]string{"odea/account.quota.read": "rate_limited"},
	}, t1)

	// Deferred push without error or plan preserves both.
	afterDeferred := MergeToolAccountDeclaration(first, ToolAccountDeclaration{
		Machine:  "host-a",
		Key:      "xai:acc1",
		Tools:    []string{"grok-build"},
		State:    "confirmed",
		Deferred: true,
	}, t2)

	var doc map[string]any
	if err := json.Unmarshal(afterDeferred, &doc); err != nil {
		t.Fatalf("unmarshal afterDeferred: %v", err)
	}
	if doc["plan"] != "pro" {
		t.Fatalf("deferred push dropped plan: %v", doc["plan"])
	}
	hostA := doc["machines"].(map[string]any)["host-a"].(map[string]any)
	if hostA["error"] != "temporary failure (429)" {
		t.Fatalf("deferred push cleared previous error: %v", hostA["error"])
	}
	if hostA["error_code"] != "rate_limited" {
		t.Fatalf("deferred push cleared previous error_code: %v", hostA["error_code"])
	}
	mc, _ := doc["missing_codes"].(map[string]any)
	if mc["odea/account.quota.read"] != "rate_limited" {
		t.Fatalf("missing_codes = %v, want rate_limited", mc)
	}

	// Non-deferred push without error clears previous error and error_code.
	afterRead := MergeToolAccountDeclaration(afterDeferred, ToolAccountDeclaration{
		Machine:  "host-a",
		Key:      "xai:acc1",
		Tools:    []string{"grok-build"},
		State:    "confirmed",
		Deferred: false,
		Missing:  map[string]json.RawMessage{},
	}, t3)

	doc = nil
	if err := json.Unmarshal(afterRead, &doc); err != nil {
		t.Fatalf("unmarshal afterRead: %v", err)
	}
	hostA = doc["machines"].(map[string]any)["host-a"].(map[string]any)
	if _, hasErr := hostA["error"]; hasErr {
		t.Fatalf("non-deferred success should clear error, got %v", hostA["error"])
	}
	if _, hasErrCode := hostA["error_code"]; hasErrCode {
		t.Fatalf("non-deferred success should clear error_code, got %v", hostA["error_code"])
	}
	if _, hasMC := doc["missing_codes"]; hasMC {
		t.Fatalf("empty missing should clear missing_codes, got %v", doc["missing_codes"])
	}
}

func TestMergeToolAccountDeclarationKeepsOtherKeysAndMachines(t *testing.T) {
	now := time.Date(2026, 12, 13, 11, 0, 0, 0, time.UTC)
	existing := []byte(`{
		"provider_label": "Old Label",
		"backoff": {"n": 1, "until": "2026-12-13T11:10:00Z"},
		"machines": {"other-host": {"key": "xai:acc1", "state": "confirmed"}}
	}`)

	got := MergeToolAccountDeclaration(existing, ToolAccountDeclaration{
		Machine:       "host-new",
		Key:           "xai:acc1",
		ProviderLabel: "xAI",
		Tools:         []string{"grok-build"},
		State:         "confirme",
		Present:       map[string]json.RawMessage{},
		Missing:       map[string]json.RawMessage{"odea/account.quota.read": json.RawMessage(`"not supported"`)},
	}, now)

	caps := ReadCapabilities(got)
	if caps.ProviderLabel != "xAI" || caps.Backoff == nil || caps.Backoff.N != 1 {
		t.Fatalf("merged capabilities = %s", got)
	}
	if _, ok := caps.Machines["other-host"]; !ok {
		t.Fatalf("other-host lost: %s", got)
	}
	if m, ok := ReadAccountMachine(caps.Machines["host-new"]); !ok || m.State != "confirmed" {
		t.Fatalf("host-new = %s, want confirmed", caps.Machines["host-new"])
	}
	if len(caps.Present) != 0 || caps.MissingText("odea/account.quota.read") != "not supported" {
		t.Fatalf("declaration not replaced: %s", got)
	}
}
