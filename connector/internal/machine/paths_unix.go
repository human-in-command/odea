//go:build !windows

package machine

// POSIX paths, as Python's posixpath. The Windows version (paths_windows.go) was written without a Windows machine to prove it.

import (
	"os"
	"path/filepath"
	"strings"
)

func RealPath(path string) string {
	p, _ := joinReal("", path, map[string]*string{})
	if !filepath.IsAbs(p) {
		if abs, err := filepath.Abs(p); err == nil {
			return abs
		}
	}
	return filepath.Clean(p)
}

func joinReal(path, rest string, seenSet map[string]*string) (string, bool) {
	if strings.HasPrefix(rest, "/") {
		rest = rest[1:]
		path = "/"
	}
	for rest != "" {
		var name string
		name, rest, _ = strings.Cut(rest, "/")
		if name == "" || name == "." {
			continue
		}
		if name == ".." {
			if path != "" {
				var last string
				path, last = splitParts(path)
				if last == ".." {
					path = joinPath(path, "..", "..")
				}
			} else {
				path = ".."
			}
			continue
		}
		fresh := joinPath(path, name)
		st, err := os.Lstat(fresh)
		if err != nil || st.Mode()&os.ModeSymlink == 0 {
			path = fresh
			continue
		}
		if v, already := seenSet[fresh]; already {
			if v != nil {
				path = *v
				continue
			}
			return joinPath(fresh, rest), false
		}
		seenSet[fresh] = nil
		target, err := os.Readlink(fresh)
		if err != nil {
			path = fresh
			continue
		}
		var ok bool
		path, ok = joinReal(path, target, seenSet)
		if !ok {
			return joinPath(path, rest), false
		}
		c := path
		seenSet[fresh] = &c
	}
	return path, true
}

func joinPath(a string, parts ...string) string {
	out := a
	for _, p := range parts {
		switch {
		case strings.HasPrefix(p, "/"):
			out = p
		case out == "" || strings.HasSuffix(out, "/"):
			out += p
		default:
			out += "/" + p
		}
	}
	return out
}

func splitParts(p string) (string, string) {
	i := strings.LastIndexByte(p, '/') + 1
	head, queue := p[:i], p[i:]
	if head != "" && strings.Trim(head, "/") != "" {
		head = strings.TrimRight(head, "/")
	}
	return head, queue
}

func Base(p string) string { return p[strings.LastIndexByte(p, '/')+1:] }

func Dir(p string) string { t, _ := splitParts(p); return t }
