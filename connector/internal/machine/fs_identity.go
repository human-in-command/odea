package machine

// Folder identity (#1554): an opaque proof that two paths are the same folder on the same machine, read from the filesystem, never guessed from a name.
// Nothing is written inside the user's repository.

import (
	"os"
	"path/filepath"
	"strings"
)

// Empty when the folder cannot be read, and for a linked worktree (its `.git` is a file):
// such a folder is never the declared one, nor a move of it.
func FolderProof(cwd, root string) string {
	root = strings.TrimSpace(root)
	if root == "" || IsLinkedWorktree(cwd) {
		return ""
	}
	return folderIdentity(root)
}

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

// Probes the filesystem: does the same path with its case swapped reach the same folder?
// Without a letter to swap, or with any doubt, the answer is false: the strict side.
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
