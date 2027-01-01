//go:build !windows

package connector

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

func TestAllowedLaunchFolderHiddenOrExcludedUnix(t *testing.T) {
	base := machine.RealPath(t.TempDir())
	root := filepath.Join(base, "work")
	repoRoot := filepath.Join(root, "app")
	hiddenSub := filepath.Join(repoRoot, ".local", "work")
	excludedSub := filepath.Join(repoRoot, "node_modules", "pkg")
	outsideDir := filepath.Join(base, "elsewhere", "sub")
	symlinkEscape := filepath.Join(repoRoot, ".local", "escape")
	unapprovedRepo := filepath.Join(root, "unapproved")
	unapprovedHidden := filepath.Join(unapprovedRepo, ".local", "work")

	for _, dir := range []string{hiddenSub, excludedSub, outsideDir, unapprovedHidden} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(repoRoot, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(unapprovedRepo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideDir, symlinkEscape); err != nil {
		t.Fatal(err)
	}

	conn := &Connector{
		states: map[string]string{},
		repos: map[string]repos{
			"zcode": {paths: map[string]string{
				"app":        repoRoot,
				"unapproved": unapprovedRepo,
			}},
		},
		rules: &contract.Rules{
			Roots:      []string{root},
			Exclusions: []string{"node_modules"},
		},
		choices: Choices{
			"repositories": {
				machine.RepositoryKey(repoRoot): "confirmed",
			},
		},
	}

	handoffID := int64(42)
	approvedRepoName := "app"
	unapprovedRepoName := "unapproved"

	cases := []struct {
		name         string
		params       apiv3.SpawnParameters
		wantPath     string
		wantFallback folderFallback
		wantRej      bool
	}{
		{
			name:         "hidden subfolder (successor)",
			params:       apiv3.SpawnParameters{Folder: &hiddenSub, Repository: &approvedRepoName, HandoffID: &handoffID},
			wantPath:     repoRoot,
			wantFallback: folderFallback{kind: folderFallbackExcluded, former: hiddenSub},
		},
		{
			name:         "excluded subfolder (successor)",
			params:       apiv3.SpawnParameters{Folder: &excludedSub, Repository: &approvedRepoName, HandoffID: &handoffID},
			wantPath:     repoRoot,
			wantFallback: folderFallback{kind: folderFallbackExcluded, former: excludedSub},
		},
		{
			name:    "folder outside repository (successor)",
			params:  apiv3.SpawnParameters{Folder: &outsideDir, Repository: &approvedRepoName, HandoffID: &handoffID},
			wantRej: true,
		},
		{
			name:    "symlink inside repo pointing outside (successor)",
			params:  apiv3.SpawnParameters{Folder: &symlinkEscape, Repository: &approvedRepoName, HandoffID: &handoffID},
			wantRej: true,
		},
		{
			name:    "repository not approved (successor)",
			params:  apiv3.SpawnParameters{Folder: &unapprovedHidden, Repository: &unapprovedRepoName, HandoffID: &handoffID},
			wantRej: true,
		},
		{
			name:    "ordinary launch in hidden subfolder",
			params:  apiv3.SpawnParameters{Folder: &hiddenSub, Repository: &approvedRepoName},
			wantRej: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path, fallback, res, err := conn.allowedLaunchFolder("zcode", tc.params)
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if tc.wantRej {
				if res == nil || res.Status != "rejected" || path != "" || fallback.kind != folderFallbackNone {
					t.Fatalf("expected rejection, got path=%q fallback=%+v res=%v", path, fallback, res)
				}
				return
			}
			if res != nil {
				t.Fatalf("unexpected rejection: %v", res)
			}
			if path != tc.wantPath || fallback != tc.wantFallback {
				t.Fatalf("got path=%q fallback=%+v, want path=%q fallback=%+v", path, fallback, tc.wantPath, tc.wantFallback)
			}
		})
	}
}

func TestHasGitFalseWhenGitDoesNotRun(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(""), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	prev := gitVersionCheck
	gitVersionCheck = func(string) error { return fmt.Errorf("git does not run") }
	t.Cleanup(func() { gitVersionCheck = prev })
	store := newStarterStore(t.TempDir(), filepath.Join(t.TempDir(), "starter.json"))
	if store.hasGit() {
		t.Fatal("a git that does not run counts as installed")
	}
}
