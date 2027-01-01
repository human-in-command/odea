//go:build windows

package update

// On Windows a running executable can be renamed but neither deleted nor replaced: a rename onto it fails.
// So the old file is set aside: deleted if free, else renamed to `<path>.ancien-<n>` and deleted in a later pass.

import (
	"os"
	"path/filepath"
	"strconv"
	"time"
)

func Release(path string) error {
	oldOnes, _ := filepath.Glob(path + ".ancien-*")
	for _, a := range oldOnes {
		_ = os.Remove(a)
	}
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return nil
	}
	if err := os.Remove(path); err == nil {
		return nil
	}
	return os.Rename(path, path+".ancien-"+strconv.FormatInt(time.Now().UnixNano(), 36))
}
