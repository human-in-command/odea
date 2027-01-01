//go:build !windows

package machine

// Assumes POSIX paths; the Windows discovery is a separate implementation (discovery_windows.go).

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
)

func DiscoveryConf(conf *config.MachineConfig) *contract.Rules {
	var d *config.DiscoveryConfig
	if conf != nil {
		d = conf.Discovery
	}
	if d != nil && d.Disabled {
		return nil
	}
	if d == nil {
		d = &config.DiscoveryConfig{}
	}
	fallback := len(d.Roots) == 0
	sources := d.Roots
	if fallback {
		sources = []string{PersonalFolder()}
	}
	roots := []string{}
	for _, r := range sources {
		if isDriveRoot(r) {
			continue
		}
		c := Canonical(r)
		if c != "/" && IsDir(c) && !contract.Contains(roots, c) {
			roots = append(roots, c)
		}
	}
	prof := Depth
	if d.Depth != nil {
		prof = *d.Depth
	}
	period := DiscoveryS
	if d.EveryS != nil && *d.EveryS != 0 {
		period = *d.EveryS
	}
	excl := Exclusions
	if d.Exclusions != nil {
		excl = *d.Exclusions
	}
	sessions := true
	if d.Sessions != nil {
		sessions = *d.Sessions
	}
	hidden := d.Hidden != nil && *d.Hidden
	return &contract.Rules{
		Roots:        roots,
		DefaultRoots: fallback,
		Depth:        max(0, min(MaxDepth, prof)),
		Exclusions:   append([]string(nil), excl...),
		Hidden:       hidden,
		Sessions:     sessions,
		EveryS:       math.Max(MinDiscoveryS, period),
	}
}

func IsExcluded(path string, r *contract.Rules, hidden bool) bool {
	name := Base(path)
	if strings.HasPrefix(name, ".") && !hidden {
		return true
	}
	for _, pattern := range r.Exclusions {
		if strings.HasPrefix(pattern, "/") || strings.HasPrefix(pattern, "~") {
			m := Canonical(pattern)
			if path == m || strings.HasPrefix(path, strings.TrimRight(m, "/")+"/") {
				return true
			}
		} else if Fnmatch(name, pattern) {
			return true
		}
	}
	return false
}

func UnderRoot(path string, roots []string) (string, bool) {
	for _, r := range roots {
		if path == r || strings.HasPrefix(path, strings.TrimRight(r, "/")+"/") {
			return r, true
		}
	}
	return "", false
}

func AllowedPath(path string, r *contract.Rules) (string, bool) {
	if !strings.HasPrefix(path, "/") || strings.ContainsRune(path, 0) {
		return "", false
	}
	real := RealPath(path)
	root, ok := UnderRoot(real, r.Roots)
	if !ok || !IsDir(real) {
		return "", false
	}
	current := root
	for _, part := range strings.Split(real[len(root):], "/") {
		if part == "" {
			continue
		}
		current = joinPath(current, part)
		if IsExcluded(current, r, r.Hidden) {
			return "", false
		}
	}
	return real, true
}

// From `base`, not from the root: a subfolder of a worktree (kept under `.claude/`) counts like a subfolder of a repository.
func ExcludedUnder(base, real string, r *contract.Rules) bool {
	if r == nil {
		r = &contract.Rules{}
	}
	current := base
	for _, part := range strings.Split(strings.TrimPrefix(real, base), "/") {
		if part == "" {
			continue
		}
		current = joinPath(current, part)
		if IsExcluded(current, r, r.Hidden) {
			return true
		}
	}
	return false
}

func GitNature(path string) string {
	g := joinPath(path, ".git")
	if IsDir(g) {
		return "depot"
	}
	if IsRegularFile(g) {
		return "worktree"
	}
	return ""
}

func RepositoryOf(cwd string) (string, bool) {
	if !filepath.IsAbs(cwd) {
		return "", false
	}
	real := RealPath(cwd)
	if !IsDir(real) {
		return "", false
	}
	seenWorktree := false
	d := real
	for {
		switch GitNature(d) {
		case "depot":
			return d, true
		case "worktree":
			seenWorktree = true
		}
		parent := Dir(d)
		if parent == d {
			break
		}
		d = parent
	}
	home := PersonalFolder()
	if seenWorktree || real == "/" || real == RealPath(home) {
		return "", false
	}
	return real, true
}

func FindRepositories(r *contract.Rules, journal func(string)) []string {
	type step struct {
		d    string
		prof int
	}
	var file []step
	for _, x := range r.Roots {
		file = append(file, step{x, 0})
	}
	seenSet := map[string]bool{}
	visits := 0
	for len(file) > 0 && visits < MaxVisits {
		p := file[0]
		file = file[1:]
		visits++
		if GitNature(p.d) == "depot" {
			seenSet[p.d] = true
			continue
		}
		if p.prof >= r.Depth {
			continue
		}
		entries, err := os.ReadDir(p.d)
		if err != nil {
			continue
		}
		var children []string
		for _, e := range entries {
			if !e.IsDir() { // os.ReadDir: lstat, a link is not a folder
				continue
			}
			c := joinPath(p.d, e.Name())
			if !IsExcluded(c, r, r.Hidden) {
				children = append(children, c)
			}
		}
		sort.Strings(children)
		for _, c := range children {
			file = append(file, step{c, p.prof + 1})
		}
	}
	if len(file) > 0 {
		if journal != nil {
			journal(fmt.Sprintf("discovery: stopped after %d folders read (limit)", MaxVisits))
		}
	}
	out := make([]string, 0, len(seenSet))
	for d := range seenSet {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

func confirmedDirs(confirmedChoices []string) []string {
	var out []string
	for _, c := range confirmedChoices {
		real := RealPath(Expand(c))
		if real != "" && real != "/" && IsDir(real) {
			out = append(out, real)
		}
	}
	return out
}

func sessionRepoDirs(r *contract.Rules, sessionFolders []string) []string {
	if !r.Sessions {
		return nil
	}
	var out []string
	for _, c := range sessionFolders {
		d, _ := RepositoryOf(c)
		out = append(out, d)
	}
	return out
}

// Order matters: configuration, then confirmed choices, then past sessions (most recent first), then the roots; a path appears once.
func Discover(r *contract.Rules, sessionFolders []string, explicitList []Pair, confirmedChoices []string, journal func(string)) []Row {
	seenSet := map[string]bool{}
	var lines []Row
	for _, e := range explicitList {
		real := RealPath(Expand(e.Path))
		if IsDir(real) && !seenSet[real] {
			seenSet[real] = true
			lines = append(lines, Row{Name: e.Name, Path: real, Source: "configuration"})
		}
	}
	if r == nil {
		return lines
	}
	taken := map[string]bool{}
	for _, l := range lines {
		taken[l.Name] = true
	}
	sources := []struct {
		name  string
		paths []string
	}{
		{"confirmed", confirmedDirs(confirmedChoices)},
		{"session", sessionRepoDirs(r, sessionFolders)},
		{"root", FindRepositories(r, journal)},
	}
	for _, src := range sources {
		var freshOnes []string
		for _, c := range src.paths {
			if c != "" && !seenSet[c] && !IsExcluded(c, r, true) {
				seenSet[c] = true
				freshOnes = append(freshOnes, c)
			}
		}
		for _, p := range Name(freshOnes, taken) {
			taken[p.Name] = true
			lines = append(lines, Row{Name: p.Name, Path: p.Path, Source: src.name})
		}
	}
	return lines
}

// Returns a typed *contract.Tree, not pyjson or `any`: the formatting for Odea lives at the caller.
func ListDir(path string, r *contract.Rules, approved func(string) bool) (*contract.Tree, error) {
	type entry struct {
		name, path string
		repo       bool
	}
	var entries []entry
	var current, parent string
	if path == "" {
		for _, x := range r.Roots {
			entries = append(entries, entry{x, x, GitNature(x) == "depot"})
		}
	} else {
		c, ok := AllowedPath(path, r)
		if !ok {
			return nil, contract.NewRefusal("%q is not an allowed folder (outside roots %s, excluded, or missing)",
				path, strings.Join(r.Roots, ", "))
		}
		current = c
		root, _ := UnderRoot(c, r.Roots)
		if c != root {
			parent = Dir(c)
		}
		readList, err := os.ReadDir(c)
		if err != nil {
			return nil, contract.NewRefusal("%q unreadable (%s)", c, errorName(err))
		}
		for _, e := range readList {
			p := joinPath(c, e.Name())
			if !IsDir(p) {
				continue
			}
			if IsExcluded(p, r, r.Hidden) {
				continue
			}
			target, ok := AllowedPath(p, r)
			if !ok {
				continue
			}
			entries = append(entries, entry{e.Name(), target, GitNature(target) == "depot"})
		}
		sort.SliceStable(entries, func(i, j int) bool {
			return strings.ToLower(entries[i].name) < strings.ToLower(entries[j].name)
		})
	}
	truncated := len(entries) > MaxEntries
	if truncated {
		entries = entries[:MaxEntries]
	}
	list := make([]contract.DirEntry, 0, len(entries))
	for _, e := range entries {
		d := contract.DirEntry{Name: e.name, Path: e.path, Repository: e.repo}
		if approved != nil {
			d.ToApprove, d.WithToApprove = !approved(e.path), true
		}
		list = append(list, d)
	}
	out := &contract.Tree{Path: current, Parent: parent, Entries: list, Truncate: truncated,
		Repository: current != "" && GitNature(current) == "depot"}
	if approved != nil && current != "" {
		out.ToApprove, out.WithToApprove = !approved(current), true
	}
	return out, nil
}

func isDriveRoot(path string) bool {
	if len(path) < 3 || !isLetter(path[0]) || path[1] != ':' {
		return false
	}
	for idx := 2; idx < len(path); idx++ {
		if path[idx] != '\\' && path[idx] != '/' {
			return false
		}
	}
	return true
}
