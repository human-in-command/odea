package connector

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

// Capability declared when the connector can prepare the starter folder.
// The server asks for the starter mode only from a connector that declares it.
const StarterMode = "starter"

// Owns the starter folder <home>/Odea/first-thread. It never adopts another folder (an existing one, a link, a neighbour, a child or a parent): only the one it created and recorded.
type starterStore struct {
	mu        sync.Mutex
	home      string
	goos      string
	statePath string // the record: {"path": "<real path>"}
	gitInit   func(dir string) error
	hasGit    func() bool
	needsGit  func(tool string) bool
}

var starterGitTools = map[string]bool{}

var gitVersionCheck = func(p string) error { return exec.Command(p, "--version").Run() }

func newStarterStore(home, statePath string) *starterStore {
	return &starterStore{home: home, goos: runtime.GOOS, statePath: statePath, gitInit: gitInit,
		hasGit: func() bool {
			p := findGit()
			if p == "" {
				return false
			}
			return gitVersionCheck(p) == nil
		},
		needsGit: func(tool string) bool { return starterGitTools[tool] }}
}

func gitInit(dir string) error {
	git := findGit()
	if git == "" {
		return fmt.Errorf("git init: git not found")
	}
	cmd := exec.Command(git, "-C", dir, "init", "--quiet")
	cmd.Stdin = nil
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git init: %w: %s", err, out)
	}
	return nil
}

func (s *starterStore) target() string { return filepath.Join(s.home, "Odea", "first-thread") }

func (s *starterStore) supported() bool {
	return s != nil && filepath.IsAbs(s.home) && s.statePath != ""
}

type starterRecord struct {
	Path string `json:"path"`
}

func (s *starterStore) record() string {
	raw, err := os.ReadFile(s.statePath)
	if err != nil {
		return ""
	}
	var r starterRecord
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	return r.Path
}

func isRealDir(path string) bool {
	st, err := os.Lstat(path)
	return err == nil && st.IsDir() && st.Mode()&os.ModeSymlink == 0
}

func (s *starterStore) is(folder string) bool {
	if s == nil || folder == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := s.record()
	if rec == "" {
		return false
	}
	real := machine.RealPath(folder)
	return turnspine.SamePath(s.goos, real, rec) &&
		turnspine.SamePath(s.goos, rec, machine.RealPath(s.target())) && isRealDir(rec)
}

// Never adopts a folder it did not create: an unrecorded target (folder, file or link) is refused.
func (s *starterStore) ensure() (string, error) {
	if !s.supported() {
		return "", contract.NewRefusal("the starter folder cannot be prepared on this machine (the home folder is missing)")
	}
	target := s.target()
	if s.is(target) {
		s.mu.Lock()
		err := s.makeRepository(target)
		s.mu.Unlock()
		if err != nil {
			return "", contract.NewFailure("cannot prepare the starter folder: %v", err)
		}
		return s.record(), nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec := s.record(); rec != "" {
		if _, err := os.Lstat(target); err == nil {
			return "", contract.NewRefusal("%s exists but is not the starter folder Odea created; it is left untouched", target)
		}
	}
	if _, err := os.Lstat(target); err == nil {
		return "", contract.NewRefusal("%s already exists and was not created by Odea; it is left untouched", target)
	}
	parent := filepath.Dir(target)
	if st, err := os.Lstat(parent); err == nil {
		if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return "", contract.NewRefusal("%s is not a plain folder; the starter folder is not created in it", parent)
		}
	} else if err := os.Mkdir(parent, 0o755); err != nil {
		return "", contract.NewFailure("cannot create %s: %v", parent, err)
	}
	if err := os.Mkdir(target, 0o700); err != nil {
		return "", contract.NewFailure("cannot create %s: %v", target, err)
	}
	if err := s.makeRepository(target); err != nil {
		_ = os.Remove(target)
		return "", contract.NewFailure("cannot prepare the starter folder: %v", err)
	}
	real := machine.RealPath(target)
	if err := s.write(real); err != nil {
		return "", contract.NewFailure("cannot record the starter folder: %v", err)
	}
	return real, nil
}

func findGit() string {
	return findGitIn(runtime.GOOS, exec.LookPath, os.Stat)
}

func findGitIn(goos string, lookPath func(string) (string, error), stat func(string) (os.FileInfo, error)) string {
	if p, err := lookPath("git"); err == nil {
		return p
	}
	if goos == "windows" {
		for _, c := range []string{`C:\Program Files\Git\cmd\git.exe`, `C:\Program Files (x86)\Git\cmd\git.exe`} {
			if _, err := stat(c); err == nil {
				return c
			}
		}
	}
	return ""
}

func (s *starterStore) makeRepository(target string) error {
	if !s.hasGit() {
		return nil
	}
	if _, err := os.Lstat(filepath.Join(target, ".git")); err == nil {
		return nil
	}
	return s.gitInit(target)
}

func (s *starterStore) write(real string) error {
	raw, err := json.Marshal(starterRecord{Path: real})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.statePath), 0o700); err != nil {
		return err
	}
	tmp := s.statePath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.statePath)
}

func (c *Connector) starterStore() *starterStore {
	c.starterOnce.Do(func() {
		if c.StarterState != "" {
			c.starter = newStarterStore(machine.PersonalFolder(), c.StarterState)
		}
	})
	return c.starter
}

func (c *Connector) EnsureStarter() (string, error) {
	s := c.starterStore()
	if s == nil {
		return "", contract.NewRefusal("the starter folder is not available on this machine")
	}
	return s.ensure()
}

func (c *Connector) StarterSupported() bool { return c.starterStore().supported() }

func (c *Connector) TrustForLaunch(folder string) bool {
	return c.UnderConfirmedRoot(folder) || c.starterStore().is(folder)
}

func (c *Connector) ApprovedForLaunch(repo string) bool {
	return c.ProjectApproved(repo)
}

// The starter folder is not a project of the machine: it must never be offered for approval, though the tools' history holds it.
func (c *Connector) withoutStarter(lines []machine.Row) []machine.Row {
	s := c.starterStore()
	var out []machine.Row
	for _, l := range lines {
		if !s.is(l.Path) {
			out = append(out, l)
		}
	}
	if out == nil {
		return lines[:0:0]
	}
	return out
}

type folderFallbackKind int

const (
	folderFallbackNone folderFallbackKind = iota
	folderFallbackVanished
	folderFallbackExcluded
)

type folderFallback struct {
	kind   folderFallbackKind
	former string
}

func (fb folderFallback) note() string {
	switch fb.kind {
	case folderFallbackVanished:
		return vanishedFolderNote
	case folderFallbackExcluded:
		return excludedFolderNote(fb.former)
	default:
		return ""
	}
}

func (fb folderFallback) actionDetail() string {
	switch fb.kind {
	case folderFallbackVanished:
		return " ; launched from the repository root: the requested folder was missing on this machine"
	case folderFallbackExcluded:
		return " ; launched from the repository root: the requested folder was under a hidden or excluded path"
	default:
		return ""
	}
}

func (c *Connector) launchFolder(name string, e contract.State, p apiv3.SpawnParameters) (path string, fallback folderFallback, refusal *ActionResult, err error) {
	if p.Starter {
		path, refusal, err = c.starterLaunch(name, e, p)
		return path, folderFallback{}, refusal, err
	}
	if textOf(p.Folder) != "" {
		return c.allowedLaunchFolder(name, p)
	}
	path, refusal, err = c.declaredRepoPath(name, p)
	return path, folderFallback{}, refusal, err
}

func (c *Connector) starterLaunch(name string, e contract.State, p apiv3.SpawnParameters) (string, *ActionResult, error) {
	if textOf(p.Folder) != "" || textOf(p.Repository) != "" {
		return "", result("rejected", "starter folder: a launch names either the starter folder or a project, not both"), nil
	}
	if y, ok := e.(contract.Yes); !ok || !y.HasMode(StarterMode) {
		return "", result("rejected", "starter folder not available for "+name+" on this machine"), nil
	}
	if s := c.starterStore(); s != nil && s.needsGit(name) && !s.hasGit() {
		return "", result("rejected", name+" needs Git to start in the starter folder: install Git on this machine, then start again"), nil
	}
	real, err := c.EnsureStarter()
	if err == nil {
		return real, nil, nil
	}
	if res, ok := errorStatus(err); ok {
		return "", res, nil
	}
	return "", nil, err
}

type folderEnv struct {
	goos          string
	isAbs         func(string) bool
	isDir         func(string) bool
	realPath      func(string) string
	underRoot     func(path string, roots []string) (string, bool)
	allowedFolder func(string) (string, bool)
	declaredRepo  func(name string, p apiv3.SpawnParameters) (string, *ActionResult, error)
	approvedRepo  func(string) bool
	journal       func(string)
}

func (c *Connector) defaultFolderEnv() folderEnv {
	return folderEnv{
		goos:          runtime.GOOS,
		isAbs:         filepath.IsAbs,
		isDir:         machine.IsDir,
		realPath:      machine.RealPath,
		underRoot:     machine.UnderRoot,
		allowedFolder: c.AllowedFolder,
		declaredRepo:  c.declaredRepoPath,
		approvedRepo:  c.ApprovedForLaunch,
		journal:       c.Journal,
	}
}

func isSuccessorLaunch(params apiv3.SpawnParameters) bool {
	return positiveInt(params.HandoffID) > 0 || positiveInt(params.PredecessorID) > 0 || positiveInt(params.PredecessorSessionID) > 0
}

func sameRealPath(goos, left, right string) bool {
	if goos == "windows" {
		keyLeft, keyRight := machine.WindowsKey(left), machine.WindowsKey(right)
		return keyLeft != "" && keyLeft == keyRight
	}
	return turnspine.SamePath(goos, left, right)
}

func (c *Connector) allowedLaunchFolder(name string, params apiv3.SpawnParameters) (path string, fallback folderFallback, refusal *ActionResult, err error) {
	return resolveLaunchFolder(name, params, c.defaultFolderEnv())
}

func resolveLaunchFolder(name string, params apiv3.SpawnParameters, env folderEnv) (path string, fallback folderFallback, refusal *ActionResult, err error) {
	folder := textOf(params.Folder)
	if folder == "" {
		return "", folderFallback{}, result("rejected", "folder "+folder+" outside allowed roots on this machine"), nil
	}
	if allowed, ok := env.allowedFolder(folder); ok {
		return allowed, folderFallback{}, nil, nil
	}
	if env.isAbs(folder) && !env.isDir(folder) {
		// a vanished folder (worktree deleted before the successor)
		// is not "outside the roots": say it as it is.
		repoName := textOf(params.Repository)
		reason := "no repository in launch parameters"
		if repoName != "" {
			repoPath, res, repoErr := env.declaredRepo(name, params)
			switch {
			case repoErr != nil:
				reason = fmt.Sprintf("declared repository %q lookup failed: %v", repoName, repoErr)
			case res != nil:
				reason = fmt.Sprintf("declared repository %q rejected: %v", repoName, res.Detail)
			case repoPath == "":
				reason = fmt.Sprintf("repository %q not found on this machine", repoName)
			default:
				if _, under := env.underRoot(folder, []string{repoPath}); under {
					return repoPath, folderFallback{kind: folderFallbackVanished}, nil, nil
				}
				reason = fmt.Sprintf("folder %q is outside repository %q (%q)", folder, repoName, repoPath)
			}
		}
		if env.journal != nil {
			env.journal(fmt.Sprintf("%s: vanished folder %q fallback to repository root skipped (%s)", name, folder, reason))
		}
		return "", folderFallback{}, result("rejected", "folder "+folder+" missing on this machine (deleted?)"), nil
	}
	// Successor only (#2802): existing hidden/excluded subfolder strictly under its approved repo falls back to repo root.
	if env.isAbs(folder) && env.isDir(folder) && isSuccessorLaunch(params) && textOf(params.Repository) != "" {
		repoPath, res, repoErr := env.declaredRepo(name, params)
		if repoErr == nil && repoPath != "" && res == nil && env.approvedRepo(repoPath) {
			realFolder := env.realPath(folder)
			realRepo := env.realPath(repoPath)
			if _, under := env.underRoot(realFolder, []string{realRepo}); under && !sameRealPath(env.goos, realFolder, realRepo) {
				return repoPath, folderFallback{kind: folderFallbackExcluded, former: folder}, nil, nil
			}
		}
	}
	return "", folderFallback{}, result("rejected", "folder "+folder+" outside allowed roots on this machine"), nil
}

// Prepended when a launch fell back from a deleted folder to the repository root.
// Only the connector knows the folder vanished: the server must not claim it.
const vanishedFolderNote = "Your previous folder no longer exists: you start in the repository root. " +
	"Do not change branch here; to write, create a worktree first."

func excludedFolderNote(former string) string {
	return fmt.Sprintf("Your previous folder (%s) is under a hidden or excluded path, so you start in the repository root instead. "+
		"Do not change branch here; to write, create a worktree first.", former)
}

func launchInstruction(instruction string, fallback folderFallback) string {
	note := fallback.note()
	if note == "" {
		return instruction
	}
	if instruction == "" {
		return note
	}
	return note + "\n\n" + instruction
}

func (c *Connector) declaredRepoPath(name string, p apiv3.SpawnParameters) (string, *ActionResult, error) {
	repo := textOf(p.Repository)
	path := c.repoPath(name, repo)
	if path != "" || repo == "" || c.Rules() == nil {
		return path, nil, nil
	}
	if c.Reread(true) {
		if err := c.Declare(); err != nil {
			return "", nil, err
		}
	}
	return c.repoPath(name, repo), nil, nil
}
