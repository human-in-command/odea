package machine

// Folder identity (#1554): an opaque proof that two paths, before and after a
// move, are the same folder on the same machine — never a guess from a name.
// The proof is read from the filesystem (device and inode, or volume serial and
// file index); nothing is written inside the user's repository.

import (
	"os"
	"path/filepath"
	"strings"
)

// FolderProof is the proof of the project folder a session declares from: the
// proof of root, or "" for a linked worktree (a `.git` file instead of a
// directory), which is never the declared folder nor a move of it, and when the
// folder cannot be read.
func FolderProof(cwd, root string) string {
	root = strings.TrimSpace(root)
	if root == "" || IsLinkedWorktree(cwd) {
		return ""
	}
	return folderIdentity(root)
}

// IsLinkedWorktree: the folder is the top of a git linked worktree, whose `.git`
// is a file pointing to a gitdir, not a directory.
func IsLinkedWorktree(dir string) bool {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return false
	}
	for cur := filepath.Clean(dir); ; {
		info, err := os.Lstat(filepath.Join(cur, ".git"))
		if err == nil {
			return !info.IsDir()
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return false
		}
		cur = parent
	}
}

// PathCaseInsensitive probes the filesystem under path: does the same path with
// its case swapped reach the same folder? Absent a letter to swap, or any doubt,
// the answer is false (case matters), the strict side.
func PathCaseInsensitive(path string) bool {
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	swapped := swapPathCase(path)
	if swapped == path {
		return false
	}
	a, errA := os.Stat(path)
	b, errB := os.Stat(swapped)
	if errA != nil || errB != nil {
		return false
	}
	return os.SameFile(a, b)
}

// swapPathCase swaps the case of the last path element that has a cased letter.
func swapPathCase(path string) string {
	elems := strings.Split(path, string(filepath.Separator))
	for i := len(elems) - 1; i >= 0; i-- {
		swapped := strings.Map(func(r rune) rune {
			if lower := strings.ToLower(string(r)); lower != string(r) {
				return []rune(lower)[0]
			}
			if upper := strings.ToUpper(string(r)); upper != string(r) {
				return []rune(upper)[0]
			}
			return r
		}, elems[i])
		if swapped != elems[i] {
			elems[i] = swapped
			return strings.Join(elems, string(filepath.Separator))
		}
	}
	return path
}
