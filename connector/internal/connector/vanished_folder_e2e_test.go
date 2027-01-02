package connector

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

func newVanishedFolderBench(t *testing.T) (*Connector, string, string, *[]string) {
	t.Helper()
	root := machine.RealPath(t.TempDir())
	repoRoot := filepath.Join(root, "odea")
	gitDir := filepath.Join(repoRoot, ".git")
	for _, sub := range []string{"objects", "refs"} {
		if err := os.MkdirAll(filepath.Join(gitDir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tool := &launcherTool{}
	toolName := tool.Name()

	prevTransport := api.Transport
	api.Transport = &http.Transport{}
	t.Cleanup(func() { api.Transport = prevTransport })
	api.Transport.RegisterProtocol("memory", inMemory(func(req *http.Request) (*http.Response, error) {
		body := "{}"
		if req.Method == "PUT" && req.URL.Path == "/api/v3/connector/installations" {
			body = `{"tools":[{"name":"` + toolName + `"}]}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}))

	var (
		mu   sync.Mutex
		logs []string
	)
	conn := &Connector{
		Conf:          &config.MachineConfig{},
		Machine:       machine.LocalePath(),
		Tools:         []contract.Tool{tool},
		token:         "tok",
		URL:           "memory://odea.invalid",
		choices:       ReadChoices(apiv3.ConnectorConfigResponse{}),
		states:        map[string]string{toolName: "confirmed"},
		installations: map[string]*contract.Installation{toolName: {Binary: "/bin/true"}},
		repos:         map[string]repos{},
		rules:         &contract.Rules{Roots: []string{root}, Depth: 2, Hidden: true},
		Journal: func(line string) {
			mu.Lock()
			logs = append(logs, line)
			mu.Unlock()
		},
	}
	return conn, toolName, repoRoot, &logs
}

func successorLaunchJSON(t *testing.T, toolName, folder, repo string) []byte {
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
		Tool:                 toolName,
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestLaunchFolderVanishedUnderRepoE2E(t *testing.T) {
	for _, testCase := range []struct {
		name      string
		subfolder string
	}{
		{"under .local", filepath.Join(".local", "wt-gone")},
		{"under .claude/worktrees", filepath.Join(".claude", "worktrees", "wt-gone")},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			conn, toolName, repoRoot, _ := newVanishedFolderBench(t)
			vanished := filepath.Join(repoRoot, testCase.subfolder)
			raw := successorLaunchJSON(t, toolName, vanished, "odea")
			params, _ := apiv3.DecodeActionParameters[apiv3.SpawnParameters](raw)

			gotPath, fallback, refusal, err := conn.launchFolder(toolName, contract.Yes{}, params)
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
	for _, testCase := range []struct {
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
		t.Run(testCase.name, func(t *testing.T) {
			conn, toolName, repoRoot, logs := newVanishedFolderBench(t)
			raw := successorLaunchJSON(t, toolName, testCase.folder(repoRoot), testCase.repo)
			params, _ := apiv3.DecodeActionParameters[apiv3.SpawnParameters](raw)

			gotPath, fallback, refusal, err := conn.launchFolder(toolName, contract.Yes{}, params)
			if err != nil {
				t.Fatalf("launchFolder error: %v", err)
			}
			if refusal == nil || refusal.Status != "rejected" {
				t.Fatalf("expected rejected, got path=%q fallback=%+v refusal=%+v", gotPath, fallback, refusal)
			}
			joined := strings.Join(*logs, "\n")
			if !strings.Contains(joined, "vanished folder") || !strings.Contains(joined, testCase.wantReason) {
				t.Fatalf("journal = %q, want reason %q", joined, testCase.wantReason)
			}
		})
	}
}
