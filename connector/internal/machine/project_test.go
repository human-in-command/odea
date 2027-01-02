package machine

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func testPath(unixPath string) string {
	if runtime.GOOS != "windows" {
		return unixPath
	}
	if unixPath == "/" {
		return `C:\`
	}
	return "C:" + filepath.FromSlash(unixPath)
}

func rulesFor(git map[string]string, ticked ...string) ProjectRules {
	normGit := make(map[string]string, len(git))
	for k, v := range git {
		normGit[filepath.ToSlash(testPath(k))] = testPath(v)
	}
	normTicked := make([]string, len(ticked))
	for i, t := range ticked {
		normTicked[i] = testPath(t)
	}
	return ProjectRules{
		Home: testPath("/home/u"),
		Goos: runtime.GOOS,
		GitRoot: func(f string) string {
			fs := filepath.ToSlash(f)
			for prefix, root := range normGit {
				if fs == prefix || strings.HasPrefix(fs, prefix+"/") {
					return root
				}
			}
			return ""
		},
		WorkRoot: func(f string) string {
			fs := filepath.ToSlash(f)
			for prefix := range normGit {
				if fs == prefix || strings.HasPrefix(fs, prefix+"/") {
					return filepath.FromSlash(prefix)
				}
			}
			return ""
		},
		Approved: func(p string) bool {
			for _, t := range normTicked {
				if t == p {
					return true
				}
			}
			return false
		},
		Roots: func() []string { return []string{testPath("/work")} },
	}
}

func TestResolveProjectGitKeepsItsRoot(t *testing.T) {
	r := rulesFor(map[string]string{"/work/app": "/work/app"})
	p, err := ResolveProject(testPath("/work/app/sub/dir"), r)
	if err != nil || p.Kind != ProjectGit || p.Root != testPath("/work/app") {
		t.Fatalf("got %+v, %v", p, err)
	}
}

func TestResolveProjectSubmoduleBelongsToEnclosingProject(t *testing.T) {
	r := rulesFor(map[string]string{"/work/app/mod": "/work/app/.git/modules/mod"})
	p, err := ResolveProject(testPath("/work/app/mod"), r)
	if err != nil || p.Root != testPath("/work/app") {
		t.Fatalf("got %+v, %v", p, err)
	}
}

func TestResolveProjectFolderIsItselfWhenNothingApprovedAbove(t *testing.T) {
	p, err := ResolveProject(testPath("/work/notes"), rulesFor(nil))
	if err != nil || p.Kind != ProjectFolder || p.Root != testPath("/work/notes") || p.Work != testPath("/work/notes") {
		t.Fatalf("got %+v, %v", p, err)
	}
}

func TestResolveProjectSubfolderGoesUpToClosestApprovedFolder(t *testing.T) {
	r := rulesFor(nil, "/work/notes", "/work/notes/deep")
	p, err := ResolveProject(testPath("/work/notes/deep/x/y"), r)
	if err != nil || p.Root != testPath("/work/notes/deep") {
		t.Fatalf("closest approved: got %+v, %v", p, err)
	}
	p, _ = ResolveProject(testPath("/work/notes/other"), r)
	if p.Root != testPath("/work/notes") {
		t.Fatalf("got %+v", p)
	}
}

func TestResolveProjectGitInsideApprovedFolderStaysApart(t *testing.T) {
	r := rulesFor(map[string]string{"/work/notes/repo": "/work/notes/repo"}, "/work/notes")
	p, err := ResolveProject(testPath("/work/notes/repo/src"), r)
	if err != nil || p.Kind != ProjectGit || p.Root != testPath("/work/notes/repo") {
		t.Fatalf("got %+v, %v", p, err)
	}
	if CheckProject(p, func(string) bool { return false }) == nil {
		t.Fatal("approving the folder must not approve the repository it holds")
	}
}

func TestResolveProjectRefusesConfirmedRootAndItsParents(t *testing.T) {
	r := rulesFor(nil)
	r.Roots = func() []string { return []string{testPath("/work/sub")} }
	for _, f := range []string{testPath("/work/sub"), testPath("/work")} {
		if _, err := ResolveProject(f, r); err == nil || !strings.Contains(err.Error(), "scans for projects") {
			t.Errorf("%s: want root refusal, got %v", f, err)
		}
	}
	if _, err := ResolveProject(testPath("/work/sub/inside"), rulesFor(nil)); err != nil {
		t.Errorf("a folder below the root is fine: %v", err)
	}
}

func TestResolveProjectRootSymlinksAreResolvedBeforeComparing(t *testing.T) {
	r := rulesFor(nil)
	r.Roots = func() []string { return []string{testPath("/link")} }
	r.Real = func(p string) string {
		if p == testPath("/link") {
			return testPath("/work/real")
		}
		return p
	}
	if _, err := ResolveProject(testPath("/work/real"), r); err == nil {
		t.Fatal("a folder equal to a root through a link must be refused")
	}
}

func TestResolveProjectRefusesHomeAndDiskRoot(t *testing.T) {
	for _, f := range []string{testPath("/home/u"), testPath("/")} {
		if _, err := ResolveProject(f, rulesFor(nil)); err == nil || !strings.Contains(err.Error(), "home directory or a disk root") {
			t.Errorf("%s: got %v", f, err)
		}
	}
	r := rulesFor(map[string]string{"/home/u": "/home/u"})
	if _, err := ResolveProject(testPath("/home/u/dotfiles"), r); err == nil {
		t.Error("home under git must stay refused")
	}
	if _, err := ResolveProject(testPath("/home/u/x"), rulesFor(nil, "/home/u")); err == nil {
		t.Error("an approved home must stay refused")
	}
}

func TestResolveProjectRefusesRelativeOrEmptyFolder(t *testing.T) {
	for _, f := range []string{"", "rel/dir"} {
		if _, err := ResolveProject(f, rulesFor(nil)); err == nil {
			t.Errorf("%q must be refused", f)
		}
	}
}

func TestResolveProjectGitInitKeepsTheProjectRoot(t *testing.T) {
	before, _ := ResolveProject(testPath("/work/notes/a"), rulesFor(nil, "/work/notes"))
	after, _ := ResolveProject(testPath("/work/notes/a"), rulesFor(map[string]string{"/work/notes": "/work/notes"}, "/work/notes"))
	if before.Root != testPath("/work/notes") || after.Root != before.Root {
		t.Fatalf("before %+v after %+v", before, after)
	}
	if before.Kind != ProjectFolder || after.Kind != ProjectGit {
		t.Fatalf("kinds: %v %v", before.Kind, after.Kind)
	}
}

func TestCheckProjectUsesTheJudgeAndRefusesWithTheSharedMessage(t *testing.T) {
	p := Project{Root: "/work/notes", Work: "/work/notes", Kind: ProjectFolder}
	if err := CheckProject(p, func(string) bool { return true }); err != nil {
		t.Fatalf("approved: %v", err)
	}
	for _, judge := range []func(string) bool{nil, func(string) bool { return false }} {
		err := CheckProject(p, judge)
		if err == nil || !strings.Contains(err.Error(), "project not approved") || !strings.Contains(err.Error(), "Machines view") {
			t.Fatalf("got %v", err)
		}
	}
}

func TestRootConflict(t *testing.T) {
	roots := []string{"/work/sub"}
	for f, want := range map[string]bool{"/work/sub": true, "/work": true, "/": true, "/work/sub/in": false, "/work/other": false, "/worker": false} {
		if got := RootConflict("linux", f, roots); got != want {
			t.Errorf("%s: got %v", f, got)
		}
	}
	if !RootConflict("windows", `C:\Work`, []string{`c:\work\sub`}) {
		t.Error("windows compares without case")
	}
}
