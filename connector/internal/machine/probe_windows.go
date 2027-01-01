//go:build windows

package machine

import "os"

func LockHeld(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	return FileLockHeld(f)
}
