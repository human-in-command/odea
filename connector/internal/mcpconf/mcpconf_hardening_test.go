package mcpconf

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeGit(t *testing.T, out string, code int, stderr string, err error) {
	t.Helper()
	prev := runGit
	runGit = func(string) (string, int, string, error) { return out, code, stderr, err }
	t.Cleanup(func() { runGit = prev })
}

func TestExcludeGitPathNonGitFolderIsNotAnError(t *testing.T) {
	fakeGit(t, "", 128, "fatal: not a git repository (or any of the parent directories): .git\n", nil)
	dir := t.TempDir()
	if err := ExcludeGitPath(dir, ".cursor/mcp.json"); err != nil {
		t.Fatalf("a folder outside any repository must be ignored: %v", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("nothing must be created in a non-git folder: %v", entries)
	}
}

func TestExcludeGitPathOtherGitFailuresStayErrors(t *testing.T) {
	cases := map[string]struct {
		code   int
		stderr string
		err    error
	}{
		"dubious ownership": {128, "fatal: detected dubious ownership in repository", nil},
		"other exit code":   {1, "fatal: not a git repository", nil},
		"cannot run git":    {0, "", errors.New("executable file not found")},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			fakeGit(t, "", c.code, c.stderr, c.err)
			if err := ExcludeGitPath(t.TempDir(), ".cursor/mcp.json"); err == nil {
				t.Fatal("must stay an error")
			}
		})
	}
}

func TestExcludeGitPathGitRepoWritesExclude(t *testing.T) {
	common := filepath.Join(t.TempDir(), ".git")
	fakeGit(t, common+"\n", 0, "", nil)
	if err := ExcludeGitPath(t.TempDir(), ".cursor/mcp.json"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(common, "info", "exclude"))
	if err != nil || !strings.Contains(string(raw), ".cursor/mcp.json") {
		t.Fatalf("exclude not written: %v %q", err, raw)
	}
}

func TestNotGitRepoOnlyForGitOutsideRepoRefusal(t *testing.T) {
	if !notGitRepo(128, "fatal: not a git repository") {
		t.Fatal("the outside-repository refusal must be recognized")
	}
	if notGitRepo(0, "fatal: not a git repository") || notGitRepo(128, "fatal: detected dubious ownership") {
		t.Fatal("any other failure must stay an error")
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
