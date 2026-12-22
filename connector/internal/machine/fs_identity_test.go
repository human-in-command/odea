package machine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFolderProofSurvivesARename(t *testing.T) {
	base := t.TempDir()
	old := filepath.Join(base, "old-name")
	if err := os.Mkdir(old, 0o755); err != nil {
		t.Fatal(err)
	}
	before := FolderProof(old, old)
	if before == "" {
		t.Fatal("no folder identity for a temp folder")
	}
	moved := filepath.Join(base, "elsewhere")
	if err := os.Rename(old, moved); err != nil {
		t.Fatal(err)
	}
	if after := FolderProof(moved, moved); after != before {
		t.Fatalf("proof after rename = %q, want %q", after, before)
	}
}

func TestFolderProofDiffersForAnotherFolderWithTheSameName(t *testing.T) {
	a := filepath.Join(t.TempDir(), "app")
	b := filepath.Join(t.TempDir(), "app")
	for _, d := range []string{a, b} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	pa, pb := FolderProof(a, a), FolderProof(b, b)
	if pa == "" || pb == "" {
		t.Fatal("no folder identity for a temp folder")
	}
	if pa == pb {
		t.Fatalf("two folders share the proof %q", pa)
	}
}

func TestFolderProofIsEmptyForALinkedWorktree(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(t.TempDir(), "wt")
	if err := os.MkdirAll(filepath.Join(wt, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: "+filepath.Join(root, ".git", "worktrees", "wt")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !IsLinkedWorktree(filepath.Join(wt, "pkg")) {
		t.Fatal("a folder under a `.git` file is a linked worktree")
	}
	if IsLinkedWorktree(root) {
		t.Fatal("a folder with a `.git` directory is not a linked worktree")
	}
	if got := FolderProof(filepath.Join(wt, "pkg"), root); got != "" {
		t.Fatalf("worktree proof = %q, want none", got)
	}
	if FolderProof(root, root) == "" {
		t.Fatal("a main repository folder has a proof")
	}
}

func TestSwapPathCase(t *testing.T) {
	sep := string(filepath.Separator)
	if got := swapPathCase(sep + "home" + sep + "a" + sep + "App"); got != sep+"home"+sep+"a"+sep+"aPP" {
		t.Fatalf("swapPathCase = %q", got)
	}
	if got := swapPathCase(sep + "123" + sep + "456"); got != sep+"123"+sep+"456" {
		t.Fatalf("no letter: swapPathCase = %q", got)
	}
}

// The probe answers for the filesystem the folder lives on: a swapped-case path
// that reaches the same folder says the machine ignores case; a swapped-case path
// that reaches nothing says it matters.
func TestPathCaseInsensitiveFollowsTheFilesystem(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "CaseProbe")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := os.Stat(swapPathCase(dir))
	if want := err == nil; PathCaseInsensitive(dir) != want {
		t.Fatalf("PathCaseInsensitive = %v on a filesystem where the swapped path stat error is %v", !want, err)
	}
	if PathCaseInsensitive(filepath.Join(t.TempDir(), "missing")) {
		t.Fatal("a missing folder is never case-insensitive (strict side)")
	}
}
