package connector

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

func newVanishedFolderBench(t *testing.T) (*Connector, string, *[]string) {
	t.Helper()
	root := machine.RealPath(t.TempDir())
	repoRoot := filepath.Join(root, "odea")
	if err := os.MkdirAll(filepath.Join(repoRoot, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "PUT" && r.URL.Path == "/api/v3/connector/installations" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"tools":[{"name":"claude-code"}]}`))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	var (
		mu   sync.Mutex
		logs []string
	)
	tool := &approvalTool{name: "claude-code"}
	c := &Connector{
		Machine:       "nomade",
		Odea:          NewClient(srv.URL, "secret"),
		tools:         map[string]contract.Tool{"claude-code": tool},
		states:        map[string]string{"claude-code": "confirmed"},
		installations: map[string]*contract.Installation{"claude-code": {Binary: "/bin/true"}},
		repos:         map[string]repos{},
		rules:         &contract.Rules{Roots: []string{root}, Hidden: true},
		Journal: func(line string) {
			mu.Lock()
			logs = append(logs, line)
			mu.Unlock()
		},
	}
	return c, repoRoot, &logs
}

func successorLaunchJSON(t *testing.T, folder, repo string) []byte {
	t.Helper()
	brief := "Take over relay"
	handoffID := int64(6709)
	instruction := "Continue work"
	machineName := "nomade"
	machineID := int64(1)
	role := "Dev"
	predID := int64(42)
	raw, err := json.Marshal(apiv3.SpawnParameters{
		Brief:                &brief,
		CWD:                  &folder,
		Folder:               &folder,
		HandoffID:            &handoffID,
		Instruction:          &instruction,
		Machine:              &machineName,
		MachineID:            &machineID,
		Name:                 &role,
		PredecessorID:        &predID,
		PredecessorSessionID: &predID,
		Repo:                 &repo,
		Repository:           &repo,
		Role:                 &role,
		Tool:                 "claude-code",
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestLaunchFolderVanishedUnderRepoE2E(t *testing.T) {
	for _, tc := range []struct {
		name      string
		subfolder string
	}{
		{"under .local", filepath.Join(".local", "wt-gone")},
		{"under .claude/worktrees", filepath.Join(".claude", "worktrees", "wt-gone")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, repoRoot, _ := newVanishedFolderBench(t)
			vanished := filepath.Join(repoRoot, tc.subfolder)
			raw := successorLaunchJSON(t, vanished, "odea")
			p, _ := apiv3.DecodeActionParameters[apiv3.SpawnParameters](raw)

			gotPath, fallback, refusal, err := c.launchFolder("claude-code", contract.Yes{}, p)
			if err != nil {
				t.Fatalf("launchFolder error: %v", err)
			}
			if refusal != nil {
				t.Fatalf("unexpected refusal: %+v", refusal)
			}
			if gotPath != repoRoot {
				t.Fatalf("path = %q, want %q", gotPath, repoRoot)
			}
			if fallback.kind != folderFallbackVanished {
				t.Fatalf("fallback = %+v, want folderFallbackVanished", fallback)
			}
		})
	}
}

func TestLaunchFolderVanishedSkippedLogsReason(t *testing.T) {
	for _, tc := range []struct {
		name       string
		folder     func(repoRoot string) string
		repo       string
		wantReason string
	}{
		{
			name:       "outside repository",
			folder:     func(repoRoot string) string { return filepath.Join(filepath.Dir(repoRoot), "elsewhere", "gone") },
			repo:       "odea",
			wantReason: "outside repository",
		},
		{
			name:       "unknown repository",
			folder:     func(repoRoot string) string { return filepath.Join(repoRoot, ".local", "gone") },
			repo:       "missing-repo",
			wantReason: "not found on this machine",
		},
		{
			name:       "empty repository",
			folder:     func(repoRoot string) string { return filepath.Join(repoRoot, ".local", "gone") },
			repo:       "",
			wantReason: "no repository in launch parameters",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, repoRoot, logs := newVanishedFolderBench(t)
			raw := successorLaunchJSON(t, tc.folder(repoRoot), tc.repo)
			p, _ := apiv3.DecodeActionParameters[apiv3.SpawnParameters](raw)

			gotPath, fallback, refusal, err := c.launchFolder("claude-code", contract.Yes{}, p)
			if err != nil {
				t.Fatalf("launchFolder error: %v", err)
			}
			if refusal == nil || refusal.Status != "rejected" {
				t.Fatalf("expected rejected, got path=%q fallback=%+v refusal=%+v", gotPath, fallback, refusal)
			}
			joined := strings.Join(*logs, "\n")
			if !strings.Contains(joined, "vanished folder") || !strings.Contains(joined, tc.wantReason) {
				t.Fatalf("journal = %q, want reason %q", joined, tc.wantReason)
			}
		})
	}
}
