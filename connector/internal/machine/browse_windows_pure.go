package machine

// Compiled on every platform, so the Windows path rules are tested on Linux; windows.go plugs in the real disk.
// Same guarantees as Linux: only under the allowed roots, with UNC and `\\?\` paths refused as on the server.
// Stricter than Linux about links: a reparse point (symlink, junction, mount point) is never followed, neither listed nor crossed.

import (
	"sort"
	"strings"

	"odea/connector/internal/contract"
)

// The path is walked down from its root through what the disk lists: each component must appear under this name, be a folder, not a reparse point, nor pruned.
// A name Windows accepts without listing it (8.3 short name, trailing dot or space, stream) is refused: it would get around the pruning.
func WindowsBrowsablePath(path string, r *contract.Rules, profile string, d WindowsDisk) (string, string, bool) {
	c := WindowsPath(path)
	if c == "" {
		return "", "", false
	}
	raw, ok := UnderWindowsRoot(c, r.Roots)
	root := WindowsPath(raw)
	if !ok || root == "" {
		return "", "", false
	}
	sep := func(r rune) bool { return r == '\\' }
	current := root
	for _, part := range strings.FieldsFunc(c, sep)[len(strings.FieldsFunc(root, sep)):] {
		readList, err := d.Read(current)
		if err != nil {
			return "", "", false
		}
		e, ok := namedEntry(readList, part)
		if !ok || !e.Folder || e.Reparse {
			return "", "", false
		}
		current = joinWindows(current, e.Name)
		if IsExcludedWindows(current, r, r.Hidden, profile) {
			return "", "", false
		}
	}
	return current, root, true
}

// Same rule as the browser (WindowsBrowsablePath): no reparse point, 8.3 name, trailing dot or space, or stream on the way down.
// filepath.EvalSymlinks no longer resolves junctions since Go 1.23: a junction to a folder outside the roots was once allowed, and a session started in its target.
func WindowsAllowedPath(path string, r *contract.Rules, profile string, d WindowsDisk,
	isDir func(string) bool) (string, bool) {
	if r == nil {
		return "", false
	}
	c, root, ok := WindowsBrowsablePath(path, r, profile, d)
	if !ok || (c == root && !isDir(c)) {
		return "", false
	}
	return c, true
}

// A folder where case matters can hold two names differing only by case: the exact one wins, then the case-insensitive one.
func namedEntry(readList []WindowsEntry, name string) (WindowsEntry, bool) {
	for _, e := range readList {
		if e.Name == name {
			return e, true
		}
	}
	for _, e := range readList {
		if strings.EqualFold(e.Name, name) {
			return e, true
		}
	}
	return WindowsEntry{}, false
}

func browsedRepository(path string, d WindowsDisk) bool {
	if d.Stat == nil {
		return false
	}
	e, err := d.Stat(joinWindows(path, ".git"))
	return err == nil && e.Folder && !e.Reparse
}

func ListWindowsDir(path string, r *contract.Rules, profile string, d WindowsDisk,
	approved func(string) bool) (*contract.Tree, error) {
	var entries []contract.DirEntry
	var current, parent string
	if path == "" {
		for _, x := range r.Roots {
			if c := WindowsPath(x); c != "" {
				entries = append(entries, contract.DirEntry{Name: c, Path: c, Repository: browsedRepository(c, d)})
			}
		}
	} else {
		if WindowsPath(path) == "" {
			return nil, contract.NewRefusal("%q is not a Windows drive-letter path "+
				"(UNC, relative or `..` path refused)", path)
		}
		c, root, ok := WindowsBrowsablePath(path, r, profile, d)
		if !ok {
			return nil, contract.NewRefusal("%q is not an allowed folder (outside roots %s, excluded, "+
				"symlink/junction, or missing)", path, strings.Join(r.Roots, ", "))
		}
		current = c
		if c != root {
			parent = windowsDir(c)
		}
		readList, err := d.Read(c)
		if err != nil {
			return nil, contract.NewRefusal("%q unreadable (%s)", c, errorName(err))
		}
		for _, e := range readList {
			if !e.Folder || e.Reparse {
				continue
			}
			p := joinWindows(c, e.Name)
			if IsExcludedWindows(p, r, r.Hidden, profile) {
				continue
			}
			entries = append(entries, contract.DirEntry{Name: e.Name, Path: p, Repository: browsedRepository(p, d)})
		}
		sort.SliceStable(entries, func(i, j int) bool {
			return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
		})
	}
	truncated := len(entries) > MaxEntries
	if truncated {
		entries = entries[:MaxEntries]
	}
	if approved != nil {
		for i := range entries {
			entries[i].ToApprove, entries[i].WithToApprove = !approved(entries[i].Path), true
		}
	}
	if entries == nil {
		entries = []contract.DirEntry{}
	}
	out := &contract.Tree{Path: current, Parent: parent, Entries: entries, Truncate: truncated,
		Repository: current != "" && browsedRepository(current, d)}
	if approved != nil && current != "" {
		out.ToApprove, out.WithToApprove = !approved(current), true
	}
	return out, nil
}
