//go:build windows

package machine

import "path/filepath"

func RealPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return filepath.Clean(abs)
}

func Base(p string) string { return filepath.Base(p) }

func Dir(p string) string { return filepath.Dir(p) }
