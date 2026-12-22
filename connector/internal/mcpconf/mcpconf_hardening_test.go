package mcpconf

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestExcludeGitPathNonGitFolderIsNotAnError(t *testing.T) {
	dir := t.TempDir()
	if err := ExcludeGitPath(dir, ".cursor/mcp.json"); err != nil {
		t.Fatalf("a folder outside any repository must be ignored: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
		t.Fatalf("nothing must be created in a non-git folder, stat err: %v", err)
	}
}

func TestExcludeGitPathGitRepoStillWrites(t *testing.T) {
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	if err := ExcludeGitPath(dir, ".cursor/mcp.json"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".git", "info", "exclude"))
	if err != nil || !strings.Contains(string(raw), ".cursor/mcp.json") {
		t.Fatalf("exclude not written: %v %q", err, raw)
	}
}

func TestNotGitRepoOnlyForGitOutsideRepoRefusal(t *testing.T) {
	if notGitRepo(nil, "fatal: not a git repository") {
		t.Fatal("no error is never a non-git folder")
	}
	other := exec.Command("git", "--no-such-flag")
	err := other.Run()
	if err == nil {
		t.Fatal("an unknown git flag must fail")
	}
	if notGitRepo(err, "fatal: detected dubious ownership in repository") {
		t.Fatal("another git failure must stay an error")
	}
}

func TestWriteObjectLeavesNoTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mcp.json")
	for i := 0; i < 3; i++ {
		if err := WriteObject(path, CursorDoc{Mark: CursorMark}); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "mcp.json" {
		t.Fatalf("unexpected directory content: %v", entries)
	}
}

func TestWriteObjectFailureRemovesTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mcp.json")
	if err := os.Mkdir(path, 0o700); err != nil { // rename onto a directory fails
		t.Fatal(err)
	}
	if err := WriteObject(path, CursorDoc{Mark: CursorMark}); err == nil {
		t.Fatal("rename onto a directory must fail")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("temporary file left behind: %v", entries)
	}
}

func TestWindowsHelperCmdLineIsPassedAsIs(t *testing.T) {
	got := windowsHelperCmdLine(`C:\Windows\System32\cmd.exe`, `echo "{""a"":""b""}" & type "C:\my dir\h.txt"`)
	want := `"C:\Windows\System32\cmd.exe" /S /C "echo "{""a"":""b""}" & type "C:\my dir\h.txt""`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}
