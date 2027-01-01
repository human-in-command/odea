package machine

// Named differently from RepositoryOf (discovery.go): same root word, different objects.
// A leaf package with no dependency on the core, so the ZCode adapter and delivery can both import it without a cycle.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func GitRoot(cwd string) string {
	return gitRoot(cwd, 5*time.Second)
}

// A short timeout: the ZCode hook shim waits for this answer before declaring its session.
func gitRoot(cwd string, timeout time.Duration) string {
	cmd, end := CommandWithTimeout(timeout, "git", "-C", cwd, "rev-parse", "--path-format=absolute", "--git-common-dir")
	defer end()
	cmd.Stdin = nil
	output, err := cmd.Output()
	s := strings.TrimSpace(string(output))
	if err != nil || s == "" {
		return ""
	}
	if filepath.Base(s) == ".git" {
		return filepath.Dir(s)
	}
	return s
}

// The working tree's root (`--show-toplevel`): a linked worktree stays its own root, never walked back to the main repository.
func WorkRoot(cwd string) string {
	return workRoot(cwd, 5*time.Second)
}

func workRoot(cwd string, timeout time.Duration) string {
	cmd, end := CommandWithTimeout(timeout, "git", "-C", cwd, "rev-parse", "--show-toplevel")
	defer end()
	cmd.Stdin = nil
	output, err := cmd.Output()
	s := strings.TrimSpace(string(output))
	if err != nil || s == "" {
		return ""
	}
	return filepath.Clean(s)
}

// A fabricated `.git` file pointing at a repository is not enough: the main repository must have registered the worktree (`git worktree list`).
func WorktreeOf(folder string) string {
	return worktreeOf(folder, 5*time.Second)
}

func worktreeOf(folder string, timeout time.Duration) string {
	if info, err := os.Lstat(filepath.Join(folder, ".git")); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	mainTree := gitRoot(folder, timeout)
	if mainTree == "" {
		return ""
	}
	cmd, end := CommandWithTimeout(timeout, "git", "-C", mainTree, "worktree", "list", "--porcelain")
	defer end()
	cmd.Stdin = nil
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	real := RealPath(folder)
	for i, w := range listedWorktrees(string(output)) {
		if i == 0 {
			continue
		}
		if sameDir(RealPath(w), real) {
			return mainTree
		}
	}
	return ""
}

// Asked about the declared repository, not the folder alone: this is how a worktree kept outside its repository (`../link-wt/<lot>`) is recognized.
// A repository nested in the worktree has its own root and is nobody's worktree. Each git call is bounded: the caller answers the hook shim, which waits.
func IsWorktreeOf(folder, mainTree string, timeout time.Duration) bool {
	if w := worktreeOf(folder, timeout); w != "" {
		return sameDir(w, mainTree)
	}
	tr := workRoot(folder, timeout)
	if tr == "" || tr == folder {
		return false
	}
	w := worktreeOf(tr, timeout)
	return w != "" && sameDir(w, mainTree)
}

func listedWorktrees(output string) []string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		if c, ok := strings.CutPrefix(l, "worktree "); ok && strings.TrimSpace(c) != "" {
			out = append(out, strings.TrimSpace(c))
		}
	}
	return out
}

// Git writes `C:/...` on Windows, so the comparison ignores case there.
func sameDir(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// Empty when the folder is in no project: the session is then not declared, never declared as having no repository.
func EffectiveRepository(cwd, repo string, root func(string) string) string {
	if d := strings.TrimSpace(repo); d != "" {
		return d
	}
	if r := root(cwd); r != "" {
		return filepath.Base(r)
	}
	return ""
}
