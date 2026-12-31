package claude

import (
	"os"
	"path/filepath"
)

// Brief files that earlier versions wrote for long instructions; a failure is ignored.
func removeLaunchLeftovers(stateDir string) {
	if stateDir != "" {
		_ = os.RemoveAll(filepath.Join(stateDir, "launch-instructions"))
	}
}
