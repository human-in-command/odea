package domain

import (
	"reflect"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestNormalizeGlobalMCPName(t *testing.T) {
	t.Parallel()

	got, ref := NormalizeGlobalMCPName("  host-notify  ")
	if ref != nil || got != "host-notify" {
		t.Fatalf("NormalizeGlobalMCPName valid = (%q, %+v)", got, ref)
	}
	for _, bad := range []string{
		"",
		"   ",
		"https://mcp.example.com/sse",
		"http://localhost:8080",
		"bad\nline",
		"bad\tname",
		strings.Repeat("a", MaxGlobalMCPNameLen+1),
	} {
		if _, ref := NormalizeGlobalMCPName(bad); ref == nil || ref.HTTPStatus() != 422 {
			t.Fatalf("NormalizeGlobalMCPName(%q) = %+v, want 422", bad, ref)
		}
	}
}

func TestCheckGlobalMCPChoiceFirstDecisionAndSubsequentRules(t *testing.T) {
	t.Parallel()

	detected := []string{"alpha", "beta", "gamma"}

	// Undetected name cannot be created (confirmed or excluded).
	for _, st := range []string{"confirmed", "excluded"} {
		if _, ref := CheckGlobalMCPChoice("ghost", st, true, nil, detected, nil, false); ref == nil || ref.HTTPStatus() != 422 {
			t.Fatalf("undetected %s = %+v, want 422", st, ref)
		}
	}

	// First decision when audit is off: allow without confirm -> 409 listing refused servers.
	_, ref := CheckGlobalMCPChoice("alpha", "confirmed", false, nil, detected, nil, false)
	if ref == nil || ref.HTTPStatus() != 409 || ref.Code != apiv3.CodeConfirmationRequired {
		t.Fatalf("first allow without confirm = %+v, want 409", ref)
	}
	if !strings.Contains(ref.Why, "beta") || !strings.Contains(ref.Why, "gamma") || strings.Contains(ref.Why, "alpha, beta") {
		t.Fatalf("first allow why must list refused servers (beta, gamma), got: %q", ref.Why)
	}

	// First decision when audit is off: exclude without confirm -> ALSO 409 listing all detected servers (unless locally allowed).
	_, ref = CheckGlobalMCPChoice("alpha", "excluded", false, nil, detected, []string{"gamma"}, false)
	if ref == nil || ref.HTTPStatus() != 409 || ref.Code != apiv3.CodeConfirmationRequired {
		t.Fatalf("first exclude without confirm = %+v, want 409", ref)
	}
	if !strings.Contains(ref.Why, "alpha") || !strings.Contains(ref.Why, "beta") || strings.Contains(ref.Why, "gamma") {
		t.Fatalf("first exclude why must list servers that will be refused (alpha, beta, excluding file-allowed gamma), got: %q", ref.Why)
	}

	// First decision with confirm=true succeeds.
	if name, ref := CheckGlobalMCPChoice("alpha", "excluded", true, nil, detected, nil, false); ref != nil || name != "alpha" {
		t.Fatalf("first exclude with confirm=true = (%q, %+v)", name, ref)
	}

	// Once audit is active: allowing still requires 409 confirm; excluding does NOT.
	existing := map[string]string{"alpha": "excluded", "vanished-ok": "confirmed"}
	if _, ref := CheckGlobalMCPChoice("beta", "confirmed", false, existing, detected, nil, false); ref == nil || ref.HTTPStatus() != 409 {
		t.Fatalf("subsequent allow without confirm = %+v, want 409", ref)
	}
	if name, ref := CheckGlobalMCPChoice("beta", "confirmed", true, existing, detected, nil, false); ref != nil || name != "beta" {
		t.Fatalf("subsequent allow with confirm=true = (%q, %+v)", name, ref)
	}
	if name, ref := CheckGlobalMCPChoice("beta", "excluded", false, existing, detected, nil, false); ref != nil || name != "beta" {
		t.Fatalf("subsequent exclude without confirm = (%q, %+v)", name, ref)
	}

	// Removing/excluding a vanished decision works without confirmation, while confirming a vanished server fails 422.
	if name, ref := CheckGlobalMCPChoice("vanished-ok", "excluded", false, existing, detected, nil, false); ref != nil || name != "vanished-ok" {
		t.Fatalf("exclude vanished decision = (%q, %+v)", name, ref)
	}
	if _, ref := CheckGlobalMCPChoice("vanished-ok", "confirmed", true, existing, detected, nil, false); ref == nil || ref.HTTPStatus() != 422 {
		t.Fatalf("confirm vanished decision = %+v, want 422", ref)
	}
}

func TestBuildMachineGlobalMCPView(t *testing.T) {
	t.Parallel()

	local := []string{"file-only", "both-excluded"}
	items, policy := BuildMachineGlobalMCPView(
		map[string][]string{
			"gemini":       {"alpha", "both-excluded"},
			"cursor-agent": {"alpha", "beta"},
		},
		map[string]string{
			"alpha":         "confirmed",
			"both-excluded": "excluded",
			"vanished-kept": "confirmed",
			"vanished-drop": "excluded",
		},
		&local,
	)
	if !policy.ServerAudit || !policy.FileAudit {
		t.Fatalf("policy = %+v, want both true", policy)
	}
	wantNames := []string{"alpha", "beta", "both-excluded", "file-only", "vanished-drop", "vanished-kept"}
	gotNames := make([]string, len(items))
	byName := make(map[string]apiv3.MachineGlobalMCP, len(items))
	for i, it := range items {
		gotNames[i] = it.Name
		byName[it.Name] = it
	}
	if !reflect.DeepEqual(gotNames, wantNames) {
		t.Fatalf("names = %v, want %v", gotNames, wantNames)
	}
	if a := byName["alpha"]; !a.Detected || !a.EffectiveAllowed || a.AllowedByFile || a.Missing || !reflect.DeepEqual(a.Tools, []string{"cursor-agent", "gemini"}) {
		t.Fatalf("alpha = %+v", a)
	}
	if b := byName["both-excluded"]; !b.Detected || !b.AllowedByFile || !b.EffectiveAllowed || b.State != "excluded" {
		t.Fatalf("union must keep file-allowed item effective_allowed=true: %+v", b)
	}
	if f := byName["file-only"]; f.Detected || !f.AllowedByFile || !f.EffectiveAllowed || !f.Missing {
		t.Fatalf("file-only = %+v", f)
	}
	if d := byName["vanished-drop"]; d.Detected || d.EffectiveAllowed || d.Missing || d.State != "excluded" {
		t.Fatalf("vanished-drop = %+v", d)
	}
	if v := byName["vanished-kept"]; v.Detected || v.AllowedByFile || !v.EffectiveAllowed || !v.Missing {
		t.Fatalf("vanished-kept = %+v", v)
	}
}

func TestCheckGlobalMCPChoiceRemovalAndFileAudit(t *testing.T) {
	detected := []string{"alpha"}
	existing := map[string]string{"alpha": "confirmed", "gone": "excluded"}

	// Removal never asks for confirmation, even for a vanished or unknown name.
	for _, key := range []string{"alpha", "gone", "never-seen"} {
		name, ref := CheckGlobalMCPChoice(key, GlobalMCPChoiceRemoved, false, existing, detected, nil, false)
		if ref != nil || name != key {
			t.Fatalf("remove %q = (%q, %v), want no refusal", key, name, ref)
		}
	}
	// The last decision, with no machine file audit: 409 listing the servers that
	// become allowed, accepted with confirm, free when the file keeps the audit on.
	last := map[string]string{"alpha": "confirmed"}
	_, ref := CheckGlobalMCPChoice("alpha", GlobalMCPChoiceRemoved, false, last, []string{"alpha", "beta"}, nil, false)
	if ref == nil || ref.HTTPStatus() != 409 || !strings.Contains(ref.Error(), "beta") || strings.Contains(ref.Error(), "alpha,") {
		t.Fatalf("remove last decision = %v, want 409 listing beta", ref)
	}
	if name, ref := CheckGlobalMCPChoice("alpha", GlobalMCPChoiceRemoved, true, last, nil, nil, false); ref != nil || name != "alpha" {
		t.Fatalf("remove last decision with confirm = (%q, %v)", name, ref)
	}
	if _, ref := CheckGlobalMCPChoice("alpha", GlobalMCPChoiceRemoved, false, last, nil, []string{"x"}, true); ref != nil {
		t.Fatalf("remove last decision with file audit on = %v, want free", ref)
	}
	// An unknown name is free even when it would not leave the machine empty.
	if _, ref := CheckGlobalMCPChoice("never-seen", GlobalMCPChoiceRemoved, false, last, nil, nil, false); ref != nil {
		t.Fatalf("remove unknown name = %v, want free", ref)
	}
	// An invalid name is still refused on removal.
	if _, ref := CheckGlobalMCPChoice("http://x", GlobalMCPChoiceRemoved, false, existing, detected, nil, false); ref == nil || ref.HTTPStatus() != 422 {
		t.Fatalf("remove invalid name = %v, want 422", ref)
	}

	// The machine file already audits: no start-up confirmation, excluding is free,
	// allowing still answers 409.
	fileAllowed := []string{"beta"}
	if name, ref := CheckGlobalMCPChoice("alpha", "excluded", false, nil, detected, fileAllowed, true); ref != nil || name != "alpha" {
		t.Fatalf("exclude with file audit on = (%q, %v), want accepted", name, ref)
	}
	if _, ref := CheckGlobalMCPChoice("alpha", "confirmed", false, nil, detected, fileAllowed, true); ref == nil || ref.HTTPStatus() != 409 {
		t.Fatalf("allow with file audit on = %v, want 409", ref)
	}
	if name, ref := CheckGlobalMCPChoice("alpha", "confirmed", true, nil, detected, fileAllowed, true); ref != nil || name != "alpha" {
		t.Fatalf("allow confirmed with file audit on = (%q, %v)", name, ref)
	}
	// An empty (non-nil) file allowlist still counts as audit on.
	if _, ref := CheckGlobalMCPChoice("alpha", "excluded", false, nil, detected, []string{}, true); ref != nil {
		t.Fatalf("exclude with empty file allowlist = %v, want accepted", ref)
	}
}
