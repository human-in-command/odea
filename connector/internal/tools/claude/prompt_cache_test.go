package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"odea/connector/internal/contract"
)

func TestPromptCacheUnsetIsZeroChange(t *testing.T) {
	base := contract.Launch{
		Name:        "odea-12-dev",
		Instruction: "brief",
		Permission:  "bypassPermissions",
		Model:       "claude-opus-5-5",
		Reasoning:   "high",
	}
	cmdNoIso, err := LaunchCommand("/x/claude", base)
	if err != nil {
		t.Fatalf("LaunchCommand default isolation: %v", err)
	}
	wantNoIso := []string{
		"/x/claude", "--bg", "--permission-mode", "bypassPermissions", "-n", "odea-12-dev",
		"--model", "claude-opus-5-5", "--effort", "high",
		"--settings", settingsWithoutIsolation,
		"brief",
	}
	if !reflect.DeepEqual(cmdNoIso, wantNoIso) {
		t.Fatalf("unset no-isolation command = %q, want %q", cmdNoIso, wantNoIso)
	}

	worktree := base
	worktree.Isolation = "worktree"
	cmdWorktree, err := LaunchCommand("/x/claude", worktree)
	if err != nil {
		t.Fatalf("LaunchCommand worktree: %v", err)
	}
	wantWorktree := []string{
		"/x/claude", "--bg", "--permission-mode", "bypassPermissions", "-n", "odea-12-dev",
		"--model", "claude-opus-5-5", "--effort", "high",
		"brief",
	}
	if !reflect.DeepEqual(cmdWorktree, wantWorktree) {
		t.Fatalf("unset worktree command = %q, want %q", cmdWorktree, wantWorktree)
	}

	env := BgLaunchEnv([]string{"PATH=/usr/bin", "HOME=/home/test"}, nil)
	for _, entry := range env {
		if strings.HasPrefix(entry, "CLAUDE_CODE_PROMPT_CACHE_TTL=") {
			t.Fatalf("unexpected cache TTL env var: %s", entry)
		}
	}
}

func TestLaunchSettingsPromptCacheCombinations(t *testing.T) {
	cases := []struct {
		name      string
		isolation string
		ttl       string
		want      []string
	}{
		{"aucune unset", "aucune", "", []string{"--settings", `{"worktree":{"bgIsolation":"none"}}`}},
		{"worktree unset", "worktree", "", nil},
		{"empty unset", "", "", nil},
		{"aucune 5m", "aucune", "5m", []string{"--settings", `{"promptCacheTtl":"5m","worktree":{"bgIsolation":"none"}}`}},
		{"aucune 1h", "aucune", "1h", []string{"--settings", `{"promptCacheTtl":"1h","worktree":{"bgIsolation":"none"}}`}},
		{"worktree 5m", "worktree", "5m", []string{"--settings", `{"promptCacheTtl":"5m"}`}},
		{"worktree 1h", "worktree", "1h", []string{"--settings", `{"promptCacheTtl":"1h"}`}},
		{"invalid ignored", "worktree", "2h", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := LaunchSettings(tc.isolation, tc.ttl)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("LaunchSettings(%q, %q) = %q, want %q", tc.isolation, tc.ttl, got, tc.want)
			}
			if len(got) == 2 {
				var parsed map[string]any
				if err := json.Unmarshal([]byte(got[1]), &parsed); err != nil {
					t.Fatalf("invalid JSON %q: %v", got[1], err)
				}
			}
		})
	}
}

func TestPromptCachePersistedAndRepeatedOnBgWake(t *testing.T) {
	bench, cli, _ := bgBench(t)
	key := "22222222-3333-4444-5555-666666666666"
	job := "cafe1234"
	bench.c.recordLaunched(job, key, contract.Launch{
		Folder:         t.TempDir(),
		Permission:     "bypassPermissions",
		Name:           "Cache 5m",
		PromptCacheTTL: "5m",
	}, "/x/claude")

	reloaded := &Claude{stateDir: bench.c.stateDir}
	reloaded.loadLaunched()
	conv := reloaded.byKey(key)
	if conv == nil || conv.PromptCacheTTL != "5m" || conv.Isolation != "aucune" {
		t.Fatalf("reloaded conversation = %+v, want prompt_cache_ttl=5m isolation=aucune", conv)
	}

	cmd := BgResumeCommand("/x/claude", key, "bypassPermissions", "Cache 5m", "", "", conv.Isolation, conv.PromptCacheTTL, "hello")
	idx := slices.Index(cmd, "--settings")
	if idx < 0 || idx+1 >= len(cmd) || cmd[idx+1] != `{"promptCacheTtl":"5m","worktree":{"bgIsolation":"none"}}` {
		t.Fatalf("BgResumeCommand = %q", cmd)
	}

	bench.c.lmu.Lock()
	old := bench.c.byKey(bgKey)
	old.PromptCacheTTL = ""
	bench.c.lmu.Unlock()
	delivery := bench.delivery(bgKey, filepath.Join(t.TempDir(), "dead.sock"))
	if err := delivery.Deliver("wake up", &contract.DeliveryMessage{ID: "91"}); err != nil {
		t.Fatal(err)
	}
	bench.c.drive(delivery)
	if len(cli.calls) == 0 {
		t.Fatal("expected wake command")
	}
	joined := strings.Join(cli.lines(), "\n")
	if strings.Contains(joined, "promptCacheTtl") {
		t.Fatalf("empty prompt_cache_ttl must not emit promptCacheTtl: %s", joined)
	}
	if !strings.Contains(joined, settingsWithoutIsolation) {
		t.Fatalf("expected existing bgIsolation settings: %s", joined)
	}
}

func TestCompleteFromJobParsesPromptCacheAndIsolation(t *testing.T) {
	cases := []struct {
		name    string
		flags   string
		wantIso string
		wantTTL string
	}{
		{"worktree with 5m cache", `"-n", "N", "--settings", "{\"promptCacheTtl\":\"5m\"}"`, "worktree", "5m"},
		{"no isolation with 1h cache", `"-n", "N", "--settings", "{\"promptCacheTtl\":\"1h\",\"worktree\":{\"bgIsolation\":\"none\"}}"`, "aucune", "1h"},
		{"no isolation without cache", `"-n", "N", "--settings", "{\"worktree\":{\"bgIsolation\":\"none\"}}"`, "aucune", ""},
		{"legacy without settings", `"-n", "N"`, "worktree", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bench, _, _ := bgBench(t)
			bench.c.lmu.Lock()
			conv := bench.c.byKey(bgKey)
			conv.Name, conv.Isolation, conv.PromptCacheTTL = "", "", ""
			bench.c.lmu.Unlock()
			jobDir := filepath.Join(bench.c.root, "jobs", bgJob)
			_ = os.MkdirAll(jobDir, 0o700)
			_ = os.WriteFile(filepath.Join(jobDir, "state.json"), []byte(`{"name": "N", "respawnFlags": [`+tc.flags+`]}`), 0o600)
			bench.c.lmu.Lock()
			bench.c.completeFromJob(conv)
			gotIso, gotTTL := conv.Isolation, conv.PromptCacheTTL
			bench.c.lmu.Unlock()
			if gotIso != tc.wantIso || gotTTL != tc.wantTTL {
				t.Fatalf("got isolation=%q ttl=%q, want %q / %q", gotIso, gotTTL, tc.wantIso, tc.wantTTL)
			}
		})
	}
}
