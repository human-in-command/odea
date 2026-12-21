package zcode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const bin = "/home/alice/.odea/bin/odea"

type zcodeTestConfig struct {
	Model string              `json:"model,omitempty"`
	Hooks *zcodeTestHooksRoot `json:"hooks,omitempty"`
}

type zcodeTestHooksRoot struct {
	Enabled bool                            `json:"enabled"`
	Events  map[string][]zcodeTestHookGroup `json:"events"`
}

type zcodeTestHookGroup struct {
	Hooks []zcodeTestHookEntry `json:"hooks"`
}

type zcodeTestHookEntry struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Enabled bool   `json:"enabled"`
	Timeout int    `json:"timeout,omitempty"`
}

func setupZCodeConfig(t *testing.T, content string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, path
}

func readZCodeConfig(t *testing.T, path string) (zcodeTestConfig, string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg zcodeTestConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg, string(raw)
}

const zcodeSentinel = `{
  "model": "glm",
  "hooks": {
    "enabled": true,
    "events": {
      "Stop": [{"hooks": [{"type": "command", "command": "autre-hook", "enabled": true}]}]
    }
  }
}`

// sameSettings: same settings, same groups in each event (the order of event KEYS
// means nothing to the tool: an event emptied then put back comes back last).
func sameSettings(t *testing.T, a, b zcodeTestConfig) {
	t.Helper()
	if a.Model != b.Model {
		t.Fatalf("model changed: %q != %q", a.Model, b.Model)
	}
	if a.Hooks == nil || b.Hooks == nil {
		if a.Hooks != b.Hooks {
			t.Fatalf("hooks nil mismatch: %v / %v", a.Hooks, b.Hooks)
		}
		return
	}
	if len(a.Hooks.Events) != len(b.Hooks.Events) {
		t.Fatalf("events count: %d / %d", len(a.Hooks.Events), len(b.Hooks.Events))
	}
	for k, vb := range b.Hooks.Events {
		va, ok := a.Hooks.Events[k]
		if !ok || !reflect.DeepEqual(va, vb) {
			t.Fatalf("%s : %+v != %+v", k, va, vb)
		}
	}
}

func TestZCodeMergeUnchecked(t *testing.T) {
	dir, path := setupZCodeConfig(t, zcodeSentinel)
	backups := t.TempDir()
	f := ZCodeFile(dir)
	// ZCode unticked: nothing to install, nothing changed.
	if _, err := f.InstallHooks(nil, backups); err != nil {
		t.Fatalf("unchecked: %v", err)
	}
	_, afterUnchecked := readZCodeConfig(t, path)
	if afterUnchecked != zcodeSentinel {
		t.Fatalf("unchecked modified config: %s", afterUnchecked)
	}
	// Ticked: three events, enabled and timeout set; the other hook kept.
	if _, err := f.InstallHooks(ZCodeHooks(bin), backups); err != nil {
		t.Fatal(err)
	}
	cfg, _ := readZCodeConfig(t, path)
	for _, e := range []string{"SessionStart", "UserPromptSubmit"} {
		g := cfg.Hooks.Events[e]
		if len(g) != 1 || len(g[0].Hooks) != 1 || !g[0].Hooks[0].Enabled {
			t.Fatalf("%s : %+v", e, g)
		}
	}
	stopJSON, _ := json.Marshal(cfg.Hooks.Events["Stop"])
	if !strings.Contains(string(stopJSON), "autre-hook") || !strings.Contains(string(stopJSON), "shim zcode stop") {
		t.Fatalf("Stop : %s", string(stopJSON))
	}
	// Removed: the original.
	if _, err := f.InstallHooks(nil, backups); err != nil {
		t.Fatal(err)
	}
	finalCfg, _ := readZCodeConfig(t, path)
	var origCfg zcodeTestConfig
	if err := json.Unmarshal([]byte(zcodeSentinel), &origCfg); err != nil {
		t.Fatal(err)
	}
	sameSettings(t, finalCfg, origCfg)
}

func TestMergeCreatesZCodeHooks(t *testing.T) {
	dir, path := setupZCodeConfig(t, `{"model": "x"}`)
	if _, err := ZCodeFile(dir).InstallHooks(ZCodeHooks(bin), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	cfg, raw := readZCodeConfig(t, path)
	if cfg.Hooks == nil || !cfg.Hooks.Enabled || len(cfg.Hooks.Events) != 3 {
		t.Fatalf("%s", raw)
	}
}
