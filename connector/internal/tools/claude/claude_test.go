package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/contract"
)

// Expected values recorded once with agora_outil_claude.py.

func TestTranscriptUsage(t *testing.T) {
	text := `{"type":"assistant","message":{"model":"opus","usage":{"input_tokens":10,"cache_read_input_tokens":"5","cache_creation_input_tokens":null}}}
{"type":"assistant","isSidechain":true,"message":{"model":"x","usage":{"input_tokens":99}}}
{"type":"assistant","message":{"model":"<synthetic>","usage":{"input_tokens":1}}}`
	if m, n, at, ok := TranscriptUsage(text); !ok || m != "opus" || n != 15 || at != "" {
		t.Errorf("%q %d %q %v", m, n, at, ok)
	}
	if _, _, _, ok := TranscriptUsage("coupée\"assistant\" \"usage\"\n{}"); ok {
		t.Error("rien de lisible")
	}
	// the value carries the timestamp of the message that states it.
	date := `{"type":"assistant","timestamp":"2026-10-03T23:42:53.765Z","message":{"model":"opus","usage":{"input_tokens":3}}}`
	if m, _, at, ok := TranscriptUsage(date); !ok || m != "opus" || at != "2026-10-03T23:42:53.765Z" {
		t.Errorf("%q %q %v", m, at, ok)
	}
}

func TestVersions(t *testing.T) {
	if VersionBelow("2.1.224", "2.1.30") || VersionBelow("2.1.224b", "2.1.224") || !VersionBelow("2.1", "2.1.0") ||
		!VersionBelow("2.1.99", "2.1.224") {
		t.Error("version_cle")
	}
}

// By default the session works on the repository itself
// (`worktree.bgIsolation: none`, measured on CLI 2.1.319: without it, a --bg
// session cannot write into the main tree); `--isolation worktree` sets nothing.
const withoutIsolation = `--settings {"worktree":{"bgIsolation":"none"}}`

func TestLaunchIsolation(t *testing.T) {
	d := contract.Launch{Name: "relais", Instruction: "fais", Permission: "bypassPermissions"}
	cmd, err := LaunchCommand("claude", d)
	if err != nil || strings.Join(cmd, " ") !=
		"claude --bg --permission-mode bypassPermissions -n relais "+withoutIsolation+" fais" {
		t.Fatalf("par défaut, sans isolation : %v %v", cmd, err)
	}
	d.Isolation = "worktree"
	cmd, err = LaunchCommand("claude", d)
	if err != nil || strings.Join(cmd, " ") != "claude --bg --permission-mode bypassPermissions -n relais fais" {
		t.Fatalf("isolation worktree : aucun réglage, %v %v", cmd, err)
	}
	// The setting is ONE argument (JSON, not split on spaces).
	d.Isolation = ""
	cmd, _ = LaunchCommand("claude", d)
	if cmd[len(cmd)-3] != "--settings" || cmd[len(cmd)-2] != `{"worktree":{"bgIsolation":"none"}}` {
		t.Errorf("--settings et son JSON en deux arguments : %q", cmd)
	}
}

func TestPureLaunch(t *testing.T) {
	d := contract.Launch{Folder: "/x", Name: "relais", Instruction: "fais", Permission: "bypassPermissions",
		RemoteControl: true, Args: []string{"--model", "opus"}}
	cmd, err := LaunchCommand("claude", d)
	if err != nil || strings.Join(cmd, " ") != "claude --bg --permission-mode bypassPermissions -n relais --remote-control relais "+withoutIsolation+" --model opus fais" {
		t.Errorf("%v %v", cmd, err)
	}
	for _, bad := range []contract.Launch{{Name: "n", Instruction: "c", Permission: "tout"},
		{Instruction: "c", Permission: "plan"}, {Name: "n", Instruction: "-p", Permission: "plan"}, {Name: "n", Permission: "plan"}} {
		if _, err := LaunchCommand("claude", bad); err == nil {
			t.Errorf("%+v accepté", bad)
		}
	}
	env := LaunchEnv([]string{"PATH=/bin", "CLAUDECODE=1", "CLAUDE_CODE_SESSION_ID=x", "ODEA_SESSION_ID=61", "ODEA_OFF=1",
		"HOME=/h"}, map[string]string{"X": "y"}, "relais")
	if strings.Join(env, " ") != "PATH=/bin HOME=/h X=y ODEA_ROLE=relais" {
		t.Errorf("%v", env)
	}
	if ReadBgJob("✓ backgrounded · 0665550b · nom") != "0665550b" || ReadBgJob("rien") != "" {
		t.Error("job")
	}
}

// The model requested at spawn goes through --model, before the config arguments
// and the instruction; WITHOUT a model, the command line is exactly the previous
// one (negative proof: its absence changes nothing in the behaviour).
func TestLaunchModel(t *testing.T) {
	with := contract.Launch{Name: "relais", Instruction: "fais", Permission: "bypassPermissions",
		Model: "claude-opus-5-5", Args: []string{"--suite"}}
	cmd, err := LaunchCommand("claude", with)
	if err != nil || strings.Join(cmd, " ") !=
		"claude --bg --permission-mode bypassPermissions -n relais --model claude-opus-5-5 "+withoutIsolation+" --suite fais" {
		t.Fatalf("avec modèle : %v %v", cmd, err)
	}
	without := with
	without.Model = ""
	cmd, err = LaunchCommand("claude", without)
	if err != nil || strings.Join(cmd, " ") !=
		"claude --bg --permission-mode bypassPermissions -n relais "+withoutIsolation+" --suite fais" {
		t.Fatalf("sans modèle, la ligne reste celle d'avant : %v %v", cmd, err)
	}
}

// the requested effort goes through --effort, after the model.
func TestLaunchEffort(t *testing.T) {
	d := contract.Launch{Name: "relais", Instruction: "fais", Permission: "bypassPermissions",
		Model: "claude-opus-5-5", Reasoning: "low"}
	cmd, err := LaunchCommand("claude", d)
	if err != nil || strings.Join(cmd, " ") !=
		"claude --bg --permission-mode bypassPermissions -n relais --model claude-opus-5-5 --effort low "+withoutIsolation+" fais" {
		t.Fatalf("avec effort : %v %v", cmd, err)
	}
}

func TestSettingsRead(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "settings.json"), []byte(`{"hooks": {"PermissionRequest": [{"hooks": [
		{"command": "autre"}, {"command": "/x/.odea/bin/odea cale claude permission"}]}]}}`), 0o600)
	if !placedHook(d, "PermissionRequest", placedPermissionRe) || placedHook(t.TempDir(), "PermissionRequest", placedPermissionRe) {
		t.Error("PermissionRequest")
	}
	var p map[string]projectTrust
	if err := json.Unmarshal([]byte(`{"/home/x": {"hasTrustDialogAccepted": true}, "/home/y": {"hasTrustDialogAccepted": "oui"}}`), &p); err != nil {
		t.Fatal(err)
	}
	if !IsApproved("/home/x", p) || IsApproved("/home/x/a/b", p) || IsApproved("/home/y", p) || IsApproved("/", p) {
		t.Error("approbation")
	}
}

// Claude Code's trust does not propagate from a directory to its subdirectories
// (measured: `claude --bg` refused with "Workspace not trusted" in
// acme-incubator while ~/projects is approved). Real shape of the
// ~/.claude.json `projects` section.
func TestApprovalWithoutInheritance(t *testing.T) {
	var pr map[string]projectTrust
	if err := json.Unmarshal([]byte(`{
		"/home/alice/projects": {"hasTrustDialogAccepted": true},
		"/home/alice/projects/pro/acme/forge-demo": {"hasTrustDialogAccepted": true},
		"/home/alice/projects/pro/acme/Acme-Billing": {"hasTrustDialogAccepted": false}}`), &pr); err != nil {
		t.Fatal(err)
	}
	if IsApproved("/home/alice/projects/pro/acme/acme-incubator", pr) {
		t.Error("acme-incubator n'a aucune entrée : à approuver, quoi que disent ses ancêtres")
	}
	if IsApproved("/home/alice/projects/pro/acme/Acme-Billing", pr) {
		t.Error("une entrée à false reste à approuver")
	}
	// positive proof: the exact entry, with or without a trailing separator
	if !IsApproved("/home/alice/projects/pro/acme/forge-demo", pr) ||
		!IsApproved("/home/alice/projects/pro/acme/forge-demo/", pr) || !IsApproved("/home/alice/projects", pr) {
		t.Error("un dossier approuvé lui-même est prêt")
	}
}

func TestTolerantDecodingWithWrongTypedAndNullFields(t *testing.T) {
	// TranscriptUsage: wrong-typed timestamp/isSidechain/unrelated fields must not break decoding.
	usageLine := `{"type":"assistant","timestamp":123,"isSidechain":null,"unrelated":{"nested":[1,2]},"message":{"model":"opus","usage":{"input_tokens":10,"cache_read_input_tokens":null,"unrelated":"x"}}}`
	if m, n, at, ok := TranscriptUsage(usageLine); !ok || m != "opus" || n != 10 || at != "" {
		t.Fatalf("TranscriptUsage tolerant decode failed: (%q, %d, %q, %v)", m, n, at, ok)
	}
	// RegistryActivity & RegistryStart: wrong-typed unrelated/waitingFor fields must not break decoding.
	var reg RegistryEntry
	if err := json.Unmarshal([]byte(`{"pid":42,"sessionId":"s1","status":"waiting","waitingFor":999,"statusUpdatedAt":null,"procStart":12345,"cwd":false}`), &reg); err != nil {
		t.Fatalf("RegistryEntry unmarshal failed: %v", err)
	}
	if got := RegistryStart(&reg); got != "12345" {
		t.Fatalf("RegistryStart = %q, want 12345", got)
	}
	if act, ok := RegistryActivity(&reg); !ok || act.State != contract.ActivityWaiting || act.Detail != "" {
		t.Fatalf("RegistryActivity = (%+v, %v), want waiting with empty detail", act, ok)
	}
	// placedHook and Projects must skip wrong-typed sibling entries.
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(settingsPath, []byte(`{"hooks":{"OtherEvent":"bad","PermissionRequest":["bad-group",{"hooks":["bad-item",{"command":"/x/odea shim claude permission"}]}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !placedHook(dir, "PermissionRequest", placedPermissionRe) {
		t.Fatal("placedHook failed when a sibling event/group/item had an unexpected type")
	}
	claudeJSON := filepath.Join(dir, ".claude.json")
	if err := os.WriteFile(claudeJSON, []byte(`{"projects":{"/bad":"not-an-object","/ok":{"hasTrustDialogAccepted":true}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !IsApproved("/ok", Projects(claudeJSON)) {
		t.Fatal("IsApproved failed when a sibling project entry was not an object")
	}
}
