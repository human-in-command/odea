package connector

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

func fakeStore(t *testing.T) (*starterStore, string) {
	t.Helper()
	home := machine.RealPath(t.TempDir())
	s := newStarterStore(home, filepath.Join(home, ".odea", "state", "starter.json"))
	s.hasGit = func() bool { return true }
	s.gitInit = func(dir string) error { return os.Mkdir(filepath.Join(dir, ".git"), 0o755) }
	return s, home
}

func TestStarterCreatedOnceAndRecognisedExactly(t *testing.T) {
	s, home := fakeStore(t)
	path, err := s.ensure()
	if err != nil {
		t.Fatal(err)
	}
	if !isRealDir(filepath.Join(path, ".git")) || filepath.Base(path) != "first-thread" || filepath.Base(filepath.Dir(path)) != "Odea" {
		t.Fatalf("starter folder = %s", path)
	}
	again, err := s.ensure()
	if err != nil || again != path {
		t.Fatalf("second ensure = %q, %v; want the same folder", again, err)
	}
	if !s.is(path) {
		t.Fatal("the starter folder is not recognised")
	}
	for name, other := range map[string]string{
		"home":    home,
		"parent":  filepath.Dir(path),
		"child":   filepath.Join(path, "src"),
		"sibling": path + "-2",
		"empty":   "",
	} {
		if s.is(other) {
			t.Errorf("%s %q is taken for the starter folder", name, other)
		}
	}
}

func TestStarterNeverAdoptsAnExistingFolder(t *testing.T) {
	s, home := fakeStore(t)
	existing := filepath.Join(home, "Odea", "first-thread")
	if err := os.MkdirAll(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ensure(); err == nil {
		t.Fatal("an existing, unrecorded folder was adopted")
	}
	if s.is(existing) {
		t.Fatal("an existing, unrecorded folder is taken for the starter folder")
	}
	if _, err := os.Stat(filepath.Join(existing, ".git")); err == nil {
		t.Fatal("git init ran in a folder Odea did not create")
	}
	if _, err := os.Stat(s.statePath); err == nil {
		t.Fatal("an existing folder was recorded")
	}
}

func TestStarterRefusesLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need privileges on Windows")
	}
	s, home := fakeStore(t)
	elsewhere := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "Odea"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(home, "Odea", "first-thread")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ensure(); err == nil {
		t.Fatal("a link was taken for the starter folder")
	}
	if s.is(elsewhere) || s.is(filepath.Join(home, "Odea", "first-thread")) {
		t.Fatal("a link target is taken for the starter folder")
	}
	s2, home2 := fakeStore(t)
	other := t.TempDir()
	if err := os.Symlink(other, filepath.Join(home2, "Odea")); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.ensure(); err == nil {
		t.Fatal("the starter folder was created through a linked parent")
	}
	if entries, _ := os.ReadDir(other); len(entries) != 0 {
		t.Fatalf("something was created in the link target: %v", entries)
	}
}

func TestStarterReplacedByALinkIsNoLongerTheStarter(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need privileges on Windows")
	}
	s, _ := fakeStore(t)
	path, err := s.ensure()
	if err != nil {
		t.Fatal(err)
	}
	elsewhere := t.TempDir()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, path); err != nil {
		t.Fatal(err)
	}
	if s.is(path) || s.is(elsewhere) {
		t.Fatal("a link put in place of the starter folder passes")
	}
	if _, err := s.ensure(); err == nil {
		t.Fatal("ensure accepted a link in place of the starter folder")
	}
}

func TestStarterNeedsGitAndLeavesNothingWhenGitFails(t *testing.T) {
	s, home := fakeStore(t)
	s.gitInit = func(string) error { return errors.New("boom") }
	if _, err := s.ensure(); err == nil {
		t.Fatal("a failed git init was accepted")
	}
	if _, err := os.Stat(filepath.Join(home, "Odea", "first-thread")); err == nil {
		t.Fatal("a half-made folder was left behind")
	}
	if _, err := os.Stat(s.statePath); err == nil {
		t.Fatal("a failed creation was recorded")
	}
}

func TestStarterWithoutGitIsAPlainFolderThatGitCompletesLater(t *testing.T) {
	s, home := fakeStore(t)
	s.hasGit = func() bool { return false }
	s.needsGit = func(tool string) bool { return tool == "needs-git" }
	if !s.supported() {
		t.Fatal("not supported without git: the starter folder must still be offered")
	}
	path, err := s.ensure()
	if err != nil {
		t.Fatalf("ensure without git: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(path, ".git")); err == nil {
		t.Fatal("a plain starter folder got a repository without git")
	}
	if !s.is(path) || filepath.Dir(path) != filepath.Join(home, "Odea") {
		t.Fatalf("plain starter folder %s not recorded", path)
	}
	conn := &Connector{StarterState: s.statePath}
	conn.starterOnce.Do(func() {})
	conn.starter = s
	mode := contract.Yes{Modes: []string{StarterMode}}
	if _, refusal, err := conn.starterLaunch("plain-tool", mode, apiv3.SpawnParameters{Starter: true}); refusal != nil || err != nil {
		t.Fatalf("plain tool refused without git: %+v, %v", refusal, err)
	}
	_, refusal, _ := conn.starterLaunch("needs-git", mode, apiv3.SpawnParameters{Starter: true})
	if refusal == nil || refusal.Status != "rejected" || !strings.Contains(fmt.Sprint(refusal.Detail), "install Git") {
		t.Fatalf("git tool without git = %+v, want a rejection saying to install Git", refusal)
	}
	s.hasGit = func() bool { return true }
	if _, refusal, err := conn.starterLaunch("needs-git", mode, apiv3.SpawnParameters{Starter: true}); refusal != nil || err != nil {
		t.Fatalf("git tool after git is installed = %+v, %v; want accepted without a restart", refusal, err)
	}
	if _, err := os.Lstat(filepath.Join(path, ".git")); err != nil {
		t.Fatal("the plain starter folder was not made a repository once git was installed")
	}
}

func TestStarterJudgesAcceptOnlyTheExactFolder(t *testing.T) {
	s, home := fakeStore(t)
	c := &Connector{StarterState: s.statePath}
	c.starterOnce.Do(func() {})
	c.starter = s
	path, err := s.ensure()
	if err != nil {
		t.Fatal(err)
	}
	if !c.TrustForLaunch(path) || !c.ApprovedForLaunch(path) {
		t.Fatal("the starter folder is not trusted by the launch judges")
	}
	for _, other := range []string{home, filepath.Dir(path), filepath.Join(path, "x"), t.TempDir()} {
		if c.TrustForLaunch(other) || c.ApprovedForLaunch(other) {
			t.Errorf("%s passes the launch judges", other)
		}
	}
	if c.UnderConfirmedRoot(path) || c.RepositoryApproved(path) {
		t.Fatal("the plain judges accept the starter folder")
	}
	plain := &Connector{}
	if plain.TrustForLaunch(path) || plain.ApprovedForLaunch(path) || plain.StarterSupported() {
		t.Fatal("a connector without a starter store accepts the starter folder")
	}
}

func TestStarterDeclaredAsLaunchMode(t *testing.T) {
	s, _ := fakeStore(t)
	if !s.supported() {
		t.Fatal("not supported with git and a home")
	}
	if StarterMode != "starter" {
		t.Fatalf("the declared mode is %q: the server reads it by this value", StarterMode)
	}
}

func TestDiscoveryNeverOffersTheStarterFolder(t *testing.T) {
	s, home := fakeStore(t)
	conn := &Connector{StarterState: s.statePath}
	conn.starterOnce.Do(func() {})
	conn.starter = s
	path, err := s.ensure()
	if err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(home, "work", "app")
	lines := []machine.Row{
		{Name: "first-thread", Path: path, Source: "session"},
		{Name: "app", Path: project, Source: "session"},
	}
	got := conn.withoutStarter(lines)
	if len(got) != 1 || got[0].Path != project {
		t.Fatalf("lines = %v; want only the project", got)
	}
	if len(conn.withoutStarter(lines[:1])) != 0 {
		t.Fatal("the starter folder alone must leave an empty list")
	}
	plain := &Connector{}
	if len(plain.withoutStarter(lines)) != 2 {
		t.Fatal("a connector without a starter store must keep every line")
	}
}

func TestAllowedLaunchFolderFallsBackUnderRepoRoot(t *testing.T) {
	repoRoot := t.TempDir()
	c := &Connector{states: map[string]string{}, repos: map[string]repos{}}
	c.repos["zcode"] = repos{paths: map[string]string{"x": repoRoot}}
	gone, repo, elsewhere := filepath.Join(repoRoot, "gone"), "x", "/elsewhere/gone"
	under := apiv3.SpawnParameters{Folder: &gone, Repository: &repo}
	path, fallback, res, err := c.allowedLaunchFolder("zcode", under)
	if err != nil {
		t.Fatal(err)
	}
	if res != nil {
		t.Fatalf("under-root: unexpected rejection %v", res)
	}
	if path != repoRoot || fallback.kind != folderFallbackVanished {
		t.Fatalf("under-root: path = %q, fallback = %+v, want %q and vanished", path, fallback, repoRoot)
	}
	outside := apiv3.SpawnParameters{Folder: &elsewhere, Repository: &repo}
	path, fallback, res, err = c.allowedLaunchFolder("zcode", outside)
	if err != nil {
		t.Fatal(err)
	}
	if res == nil || path != "" || fallback.kind != folderFallbackNone {
		t.Fatalf("outside-root: expected rejection without fallback, got path=%q fallback=%+v res=%v", path, fallback, res)
	}
	if res.Status != "rejected" {
		t.Fatalf("outside-root: status = %q, want rejected", res.Status)
	}
}

func TestLaunchInstructionVanishedFolderNote(t *testing.T) {
	const brief = "Take over the relay."
	if got := launchInstruction(brief, folderFallback{}); got != brief {
		t.Errorf("without fallback the instruction changed: %q", got)
	}
	vanished := folderFallback{kind: folderFallbackVanished}
	if got := launchInstruction("", vanished); got != vanishedFolderNote {
		t.Errorf("fallback without instruction = %q, want the note alone", got)
	}
	got := launchInstruction(brief, vanished)
	if !strings.HasPrefix(got, vanishedFolderNote+"\n\n") || !strings.HasSuffix(got, brief) {
		t.Errorf("fallback instruction = %q, want the note before the brief", got)
	}
	exclFB := folderFallback{kind: folderFallbackExcluded, former: "/repo/.local/work"}
	excl := exclFB.note()
	if excl == vanishedFolderNote || !strings.Contains(excl, "/repo/.local/work") {
		t.Errorf("excludedFolderNote = %q, want distinct note naming former folder", excl)
	}
	gotExcl := launchInstruction(brief, exclFB)
	if !strings.HasPrefix(gotExcl, excl+"\n\n") || !strings.HasSuffix(gotExcl, brief) {
		t.Errorf("excluded fallback instruction = %q, want excluded note before brief", gotExcl)
	}
	if vanished.actionDetail() == "" || exclFB.actionDetail() == "" || vanished.actionDetail() == exclFB.actionDetail() {
		t.Errorf("distinct actionDetail expected: vanished=%q excluded=%q", vanished.actionDetail(), exclFB.actionDetail())
	}
}

func TestResolveLaunchFolderHiddenOrExcludedWindows(t *testing.T) {
	const (
		repoRoot         = `C:\Work\App`
		hiddenSub        = `C:\Work\App\.local\work`
		excludedSub      = `C:\Work\App\node_modules\pkg`
		outsideDir       = `C:\Elsewhere\Sub`
		symlinkEscape    = `C:\Work\App\.local\escape`
		unapprovedRepo   = `C:\Work\Unapproved`
		unapprovedHidden = `C:\Work\Unapproved\.local\work`
	)
	existingDirs := map[string]bool{
		machine.WindowsKey(repoRoot):         true,
		machine.WindowsKey(hiddenSub):        true,
		machine.WindowsKey(excludedSub):      true,
		machine.WindowsKey(outsideDir):       true,
		machine.WindowsKey(symlinkEscape):    true,
		machine.WindowsKey(unapprovedRepo):   true,
		machine.WindowsKey(unapprovedHidden): true,
	}
	realTargets := map[string]string{
		machine.WindowsKey(symlinkEscape): outsideDir,
	}
	declaredRepos := map[string]string{
		"app":        repoRoot,
		"unapproved": unapprovedRepo,
	}
	approvedRepos := map[string]bool{
		machine.WindowsKey(repoRoot): true,
	}

	env := folderEnv{
		goos:  "windows",
		isAbs: func(p string) bool { return machine.WindowsKey(p) != "" },
		isDir: func(p string) bool { return existingDirs[machine.WindowsKey(p)] },
		realPath: func(p string) string {
			if target, ok := realTargets[machine.WindowsKey(p)]; ok {
				return target
			}
			return p
		},
		underRoot:     machine.UnderWindowsRoot,
		allowedFolder: func(string) (string, bool) { return "", false },
		declaredRepo: func(_ string, p apiv3.SpawnParameters) (string, *ActionResult, error) {
			return declaredRepos[textOf(p.Repository)], nil, nil
		},
		approvedRepo: func(p string) bool { return approvedRepos[machine.WindowsKey(p)] },
	}

	handoffID := int64(99)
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
			params:       apiv3.SpawnParameters{Folder: strPtr(hiddenSub), Repository: &approvedRepoName, HandoffID: &handoffID},
			wantPath:     repoRoot,
			wantFallback: folderFallback{kind: folderFallbackExcluded, former: hiddenSub},
		},
		{
			name:         "excluded subfolder (successor)",
			params:       apiv3.SpawnParameters{Folder: strPtr(excludedSub), Repository: &approvedRepoName, HandoffID: &handoffID},
			wantPath:     repoRoot,
			wantFallback: folderFallback{kind: folderFallbackExcluded, former: excludedSub},
		},
		{
			name:    "folder outside repository (successor)",
			params:  apiv3.SpawnParameters{Folder: strPtr(outsideDir), Repository: &approvedRepoName, HandoffID: &handoffID},
			wantRej: true,
		},
		{
			name:    "symlink inside repo pointing outside (successor)",
			params:  apiv3.SpawnParameters{Folder: strPtr(symlinkEscape), Repository: &approvedRepoName, HandoffID: &handoffID},
			wantRej: true,
		},
		{
			name:    "repository not approved (successor)",
			params:  apiv3.SpawnParameters{Folder: strPtr(unapprovedHidden), Repository: &unapprovedRepoName, HandoffID: &handoffID},
			wantRej: true,
		},
		{
			name:    "ordinary launch in hidden subfolder",
			params:  apiv3.SpawnParameters{Folder: strPtr(hiddenSub), Repository: &approvedRepoName},
			wantRej: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path, fallback, res, err := resolveLaunchFolder("zcode", tc.params, env)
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

func strPtr(s string) *string { return &s }

func TestRecordedStarterWithoutRepositoryFailsWhenGitInitFails(t *testing.T) {
	store, _ := fakeStore(t)
	path, err := store.ensure()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(path, ".git")); err != nil {
		t.Fatal(err)
	}
	store.gitInit = func(string) error { return errors.New("boom") }
	if _, err := store.ensure(); err == nil {
		t.Fatal("a recorded starter folder without its repository was accepted")
	}
	if !store.is(path) || !isRealDir(path) {
		t.Fatal("the recorded starter folder was removed or no longer recognised")
	}
}

func TestFindGitFallsBackToWindowsInstallPaths(t *testing.T) {
	installed := `C:\Program Files (x86)\Git\cmd\git.exe`
	noPath := func(string) (string, error) { return "", exec.ErrNotFound }
	stat := func(name string) (os.FileInfo, error) {
		if name == installed {
			return nil, nil
		}
		return nil, os.ErrNotExist
	}
	if got := findGitIn("windows", noPath, stat); got != installed {
		t.Fatalf("windows fallback = %q, want %q", got, installed)
	}
	if got := findGitIn("linux", noPath, stat); got != "" {
		t.Fatalf("linux without git = %q, want none", got)
	}
	found := func(string) (string, error) { return "/usr/bin/git", nil }
	if got := findGitIn("windows", found, stat); got != "/usr/bin/git" {
		t.Fatalf("git on PATH = %q, want the PATH one", got)
	}
}
