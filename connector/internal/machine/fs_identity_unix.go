//go:build !windows

package machine

import (
	"fmt"
	"os"
	"syscall"
)

// folderIdentity: "dev:ino" of the folder, "" when unreadable.
func folderIdentity(path string) string {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return ""
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d:%d", st.Dev, st.Ino)
}
