package machine

// Primary git remote detection (without assuming `origin`, always normalized
// without credentials or port) and main-branch merge tracking for end-of-session
// repository prompts. All git commands are strictly local and timeout-bounded.

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"odea/shared/gitremote"
)

const gitMetaTimeout = 5 * time.Second

// SelectPrimaryRemote chooses the primary remote without assuming `origin`.
// Priority:
//  1. remote tracked by `main`
//  2. remote tracked by `master`
//  3. remote tracked by `currentBranch`
//  4. remote with a `refs/remotes/<name>/HEAD` symref (preferring `main`/`master`)
//  5. the sole configured remote
//  6. `origin` if present, otherwise first remote alphabetically.
//
// Returns `(remoteName, rawURL)` or `("", "")` when no remote is configured.
func SelectPrimaryRemote(
	branchRemotes map[string]string,
	currentBranch string,
	remoteHeads map[string]string,
	remotes map[string]string,
) (string, string) {
	if len(remotes) == 0 {
		return "", ""
	}
	pick := func(name string) (string, string, bool) {
		if name == "" {
			return "", "", false
		}
		if u, ok := remotes[name]; ok && strings.TrimSpace(u) != "" {
			return name, u, true
		}
		return "", "", false
	}

	for _, b := range []string{"main", "master", strings.TrimSpace(currentBranch)} {
		if b == "" {
			continue
		}
		if name, u, ok := pick(branchRemotes[b]); ok {
			return name, u
		}
	}

	if len(remoteHeads) > 0 {
		names := make([]string, 0, len(remoteHeads))
		for r := range remoteHeads {
			if _, ok := remotes[r]; ok {
				names = append(names, r)
			}
		}
		sort.Strings(names)
		for _, r := range names {
			target := remoteHeads[r]
			if target == "main" || target == "master" {
				if name, u, ok := pick(r); ok {
					return name, u
				}
			}
		}
		for _, r := range names {
			if name, u, ok := pick(r); ok {
				return name, u
			}
		}
	}

	if len(remotes) == 1 {
		for r, u := range remotes {
			if strings.TrimSpace(u) != "" {
				return r, u
			}
		}
	}

	if name, u, ok := pick("origin"); ok {
		return name, u
	}

	all := make([]string, 0, len(remotes))
	for r, u := range remotes {
		if strings.TrimSpace(u) != "" {
			all = append(all, r)
		}
	}
	if len(all) == 0 {
		return "", ""
	}
	sort.Strings(all)
	return all[0], remotes[all[0]]
}

// ParseConfigRegexp parses `git config --get-regexp` output lines (`<key> <value>`).
func ParseConfigRegexp(output, prefix, suffix string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		sp := strings.IndexByte(line, ' ')
		if sp <= 0 {
			continue
		}
		key, val := line[:sp], strings.TrimSpace(line[sp+1:])
		if !strings.HasPrefix(key, prefix) || !strings.HasSuffix(key, suffix) {
			continue
		}
		name := key[len(prefix) : len(key)-len(suffix)]
		if name != "" && val != "" {
			out[name] = val
		}
	}
	return out
}

// ParseRemoteHeads parses `git for-each-ref --format=%(refname) %(symref) refs/remotes`
// and returns `remoteName -> targetBranch` for each `refs/remotes/<r>/HEAD` symref.
func ParseRemoteHeads(output string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		ref, sym := fields[0], fields[1]
		if !strings.HasPrefix(ref, "refs/remotes/") || !strings.HasSuffix(ref, "/HEAD") {
			continue
		}
		remoteName := strings.TrimSuffix(strings.TrimPrefix(ref, "refs/remotes/"), "/HEAD")
		prefix := "refs/remotes/" + remoteName + "/"
		if remoteName != "" && strings.HasPrefix(sym, prefix) {
			branch := strings.TrimPrefix(sym, prefix)
			if branch != "" {
				out[remoteName] = branch
			}
		}
	}
	return out
}

var runGitFunc = runGit

func runGit(cwd string, timeout time.Duration, args ...string) (string, error) {
	all := append([]string{"-C", cwd}, args...)
	cmd, end := CommandWithTimeout(timeout, "git", all...)
	defer end()
	cmd.Stdin = nil
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func readGitRemoteMetadata(cwd string, timeout time.Duration) (remotes, branchRemotes, remoteHeads map[string]string, currentBranch string) {
	rawRemotes, err := runGitFunc(cwd, timeout, "config", "--get-regexp", `^remote\..*\.url$`)
	if err != nil || rawRemotes == "" {
		return nil, nil, nil, ""
	}
	remotes = ParseConfigRegexp(rawRemotes, "remote.", ".url")
	if len(remotes) == 0 {
		return nil, nil, nil, ""
	}
	if rawBranches, err := runGitFunc(cwd, timeout, "config", "--get-regexp", `^branch\..*\.remote$`); err == nil {
		branchRemotes = ParseConfigRegexp(rawBranches, "branch.", ".remote")
	}
	if b, err := runGitFunc(cwd, timeout, "symbolic-ref", "--short", "HEAD"); err == nil {
		currentBranch = b
	}
	if rawHeads, err := runGitFunc(cwd, timeout, "for-each-ref", "--format=%(refname) %(symref)", "refs/remotes"); err == nil {
		remoteHeads = ParseRemoteHeads(rawHeads)
	}
	return remotes, branchRemotes, remoteHeads, currentBranch
}

// PrimaryRemote returns the normalized primary remote (`host/owner/repo`) of
// the git repository containing `cwd` (works from linked worktrees as well),
// or "" if the folder is not a git repository or has no remote.
func PrimaryRemote(cwd string) string {
	if strings.TrimSpace(cwd) == "" {
		return ""
	}
	remotes, branchRemotes, remoteHeads, currentBranch := readGitRemoteMetadata(cwd, gitMetaTimeout)
	if len(remotes) == 0 {
		return ""
	}
	_, rawURL := SelectPrimaryRemote(branchRemotes, currentBranch, remoteHeads, remotes)
	return gitremote.Normalize(rawURL)
}

// MainBranchHead returns `(branch, commitSHA)` for the repository's main branch
// (the primary remote's HEAD target if it exists locally, else `main`, else `master`).
// Returns `("", "")` if none exists or `cwd` is not a git repository.
func MainBranchHead(cwd string) (string, string) {
	if strings.TrimSpace(cwd) == "" {
		return "", ""
	}
	var candidates []string
	remotes, branchRemotes, remoteHeads, currentBranch := readGitRemoteMetadata(cwd, gitMetaTimeout)
	if len(remotes) > 0 {
		primaryName, _ := SelectPrimaryRemote(branchRemotes, currentBranch, remoteHeads, remotes)
		if b := remoteHeads[primaryName]; b != "" {
			candidates = append(candidates, b)
		}
	}
	candidates = append(candidates, "main", "master")
	seen := map[string]bool{}
	for _, b := range candidates {
		if b == "" || seen[b] {
			continue
		}
		seen[b] = true
		if sha, err := runGitFunc(cwd, gitMetaTimeout, "rev-parse", "--verify", "refs/heads/"+b); err == nil && sha != "" {
			return b, sha
		}
	}
	return "", ""
}

// MainBranchMerged reports whether `startBranch` has strictly advanced from
// `startSHA` (with `startSHA` remaining an ancestor, i.e. fast-forward, merge
// commit, or direct commit on the main branch).
func MainBranchMerged(cwd, startBranch, startSHA string) (merged bool, branch string, commits int) {
	if strings.TrimSpace(cwd) == "" || strings.TrimSpace(startBranch) == "" || strings.TrimSpace(startSHA) == "" {
		return false, "", 0
	}
	currentSHA, err := runGitFunc(cwd, gitMetaTimeout, "rev-parse", "--verify", "refs/heads/"+startBranch)
	if err != nil || currentSHA == "" || currentSHA == startSHA {
		return false, startBranch, 0
	}
	if _, err := runGitFunc(cwd, gitMetaTimeout, "merge-base", "--is-ancestor", startSHA, currentSHA); err != nil {
		return false, startBranch, 0
	}
	rawCount, err := runGitFunc(cwd, gitMetaTimeout, "rev-list", "--count", startSHA+".."+currentSHA)
	if err != nil {
		return false, startBranch, 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(rawCount))
	if err != nil || n <= 0 {
		return false, startBranch, 0
	}
	return true, startBranch, n
}
