package connector

import (
	"strings"
	"testing"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// What the service knows about its tools, as lines for `odea etat` and the
// final check of the installation.

func nomadView() []ToolView {
	return []ToolView{
		{
			Tool: "claude-code", Executable: s("claude"), State: "confirmed", Installed: false,
			Launch:    ToolCapabilityView{Yes: false, Reason: "claude binary not found (connector PATH, or \"binary\" in its configuration)"},
			Terminate: ToolCapabilityView{Yes: false, Reason: "claude binary not found"},
		},
		{
			Tool: "zcode", Executable: s("zcode"), State: "detected", Installed: true,
			Binary: s("/usr/local/bin/zcode"), Version: s("0.16.9"),
			Launch:    ToolCapabilityView{Yes: false, Reason: ToConfirm},
			Terminate: ToolCapabilityView{Yes: false, Reason: ToConfirm},
		},
	}
}

func TestToolLinesGap(t *testing.T) {
	terminal := func(exe string) string {
		if exe == "claude" {
			return "/home/alice/.nvm/versions/node/v22.14.0/bin/claude"
		}
		return "/usr/local/bin/zcode"
	}
	l := strings.Join(ToolLines(nomadView(), terminal), "\n")
	for _, pattern := range []string{
		"claude-code (confirmed): binary not found by the service",
		"spawn: no — claude binary not found",
		"mismatch: this terminal finds claude at /home/alice/.nvm/versions/node/v22.14.0/bin/claude, the service does not",
		"odea install --review",
		"zcode 0.16.9 (detected): /usr/local/bin/zcode",
		"spawn: no — tool detected, waiting for its owner's confirmation in Odea's Machines view",
		"→ Odea's Machines view: only the owner can confirm zcode (Use button)",
	} {
		if !strings.Contains(l, pattern) {
			t.Errorf("manque %q dans :\n%s", pattern, l)
		}
	}
	if strings.Count(l, "mismatch") != 1 {
		t.Errorf("un seul écart (zcode : même chemin) :\n%s", l)
	}
}

func TestToolLinesAllYes(t *testing.T) {
	v := []ToolView{{
		Tool: "claude-code", Executable: s("claude"), State: "confirmed", Installed: true,
		Binary:           s("/home/alice/.nvm/versions/node/v22.14.0/bin/claude"),
		ConfiguredBinary: s("/home/alice/.nvm/versions/node/v22.14.0/bin/claude"),
		Version:          s("2.1.295"),
		Launch:           ToolCapabilityView{Yes: true},
		Terminate:        ToolCapabilityView{Yes: true},
	}}
	l := strings.Join(ToolLines(v, func(string) string { return "" }), "\n")
	if !strings.Contains(l, "claude-code 2.1.295 (confirmed): /home/alice/.nvm/versions/node/v22.14.0/bin/claude (config.json)") ||
		!strings.Contains(l, "spawn: yes · terminate: yes") || strings.Contains(l, "mismatch") {
		t.Fatalf("%s", l)
	}
	if len(ToolLines(nil, nil)) != 1 {
		t.Fatal("aucun outil : une ligne qui le dit")
	}
}

func TestFinalVerification(t *testing.T) {
	ok, l := VerifyCapabilities(nomadView(), map[string]bool{"claude-code": true})
	if ok {
		t.Fatal("claude-code ne lance pas : vérification en échec")
	}
	j := strings.Join(l, "\n")
	if !strings.Contains(j, "claude-code: spawn no") || !strings.Contains(j, "claude binary not found") ||
		strings.Contains(j, "zcode") {
		t.Fatalf("seuls les outils retenus : %s", j)
	}
	v := []ToolView{{
		Tool: "claude-code", State: "confirmed", Installed: true,
		Launch:    ToolCapabilityView{Yes: true},
		Terminate: ToolCapabilityView{Yes: true},
	}}
	ok, l = VerifyCapabilities(v, map[string]bool{"claude-code": true})
	if !ok || !strings.Contains(strings.Join(l, ""), "claude-code: spawn yes, terminate yes") {
		t.Fatalf("%v %v", ok, l)
	}
	ok, l = VerifyCapabilities(v, map[string]bool{"zcode": true})
	if ok || !strings.Contains(strings.Join(l, ""), "zcode: not seen by the service") {
		t.Fatalf("outil retenu absent : %v %v", ok, l)
	}

	// Non-launcher tools (can_launch == false) emit an observation-only line
	// and never fail installation verification.
	obsView := []ToolView{
		{
			Tool: "claude-code", State: "confirmed", Installed: true, CanLaunch: b(true),
			Launch:    ToolCapabilityView{Yes: true, Kind: "yes"},
			Terminate: ToolCapabilityView{Yes: true, Kind: "yes"},
		},
		{
			Tool: "cursor-ide", State: "confirmed", Installed: true, CanLaunch: b(false),
			Launch:    ToolCapabilityView{Yes: false, Kind: "unsupported", Reason: "adapter cursor-ide does not implement lancer()"},
			Terminate: ToolCapabilityView{Yes: false, Kind: "unsupported", Reason: "adapter cursor-ide does not implement terminer()"},
		},
	}
	ok, l = VerifyCapabilities(obsView, map[string]bool{"claude-code": true, "cursor-ide": true})
	if !ok {
		t.Fatalf("non-launcher tool must not fail VerifyCapabilities: %v", l)
	}
	if !strings.Contains(strings.Join(l, "\n"), "cursor-ide: observation only") {
		t.Fatalf("expected observation-only line for cursor-ide, got: %v", l)
	}
}

func TestCapabilityViewKind(t *testing.T) {
	if got := capabilityView(contract.Yes{}); got.Kind != "yes" {
		t.Fatalf("Yes kind = %v, want yes", got.Kind)
	}
	if got := capabilityView(contract.No{Reason: ToConfirm, Kind: apiv3.CapabilityUnavailable}); got.Kind != "unavailable" {
		t.Fatalf("No unavailable kind = %v, want unavailable", got.Kind)
	}
	if got := capabilityView(contract.No{Reason: "not implemented"}); got.Kind != "unsupported" {
		t.Fatalf("No default kind = %v, want unsupported", got.Kind)
	}
}

func TestToolsFromResponseAndToolLinesTolerance(t *testing.T) {
	if got := ToolsFromResponse(nil); got != nil {
		t.Fatalf("ToolsFromResponse(nil) = %v, want nil", got)
	}
	raw := []any{
		map[string]any{
			"tool":              "claude-code",
			"executable":        nil,
			"state":             "confirmed",
			"installed":         true,
			"binary":            nil,
			"configured_binary": nil,
			"version":           nil,
			"compatibility":     nil,
			"launch":            map[string]any{"yes": true, "kind": "yes"},
			"terminate":         map[string]any{"yes": true, "kind": "yes"},
			"extra":             "ignored",
		},
		map[string]any{
			"tool":       "cursor-ide",
			"state":      "confirmed",
			"installed":  true,
			"can_launch": false,
			"launch":     map[string]any{"yes": false, "kind": "unsupported", "reason": "no launch"},
			"terminate":  map[string]any{"yes": false, "kind": "unsupported", "reason": "no term"},
		},
	}
	view := ToolsFromResponse(raw)
	lines := strings.Join(ToolLines(view, func(string) string { return "/usr/bin/claude" }), "\n")
	if !strings.Contains(lines, "claude-code (confirmed): binary not found by the service") ||
		!strings.Contains(lines, "spawn: yes · terminate: yes") ||
		strings.Contains(lines, "mismatch:") {
		t.Fatalf("unexpected ToolLines output:\n%s", lines)
	}
	ok, verifyLines := VerifyCapabilities(view, map[string]bool{"claude-code": true, "cursor-ide": true})
	if !ok {
		t.Fatalf("expected VerifyCapabilities ok=true, got %v", verifyLines)
	}
	joined := strings.Join(verifyLines, "\n")
	if !strings.Contains(joined, "claude-code: spawn yes, terminate yes") ||
		!strings.Contains(joined, "cursor-ide: observation only") {
		t.Fatalf("unexpected VerifyCapabilities output:\n%s", joined)
	}
}
