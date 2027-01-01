package cursor

// The CLI rewrites `~/.cursor/cli-config.json` on each turn (0664 under the server's umask) and it carries the token: its permissions are tightened on Linux and macOS, its content never read. A failed chmod does not stop the turn.
// No global umask: it would affect every file the connector writes.

import (
	"os"
	"path/filepath"
)

// cliConfigName: the token file. Its content is never opened.
const cliConfigName = "cli-config.json"

func wantedRights(path string, mode os.FileMode) os.FileMode {
	perm := mode.Perm()
	var ceiling os.FileMode
	switch {
	case filepath.Base(path) == cliConfigName:
		ceiling = 0o600
	case mode.IsDir():
		ceiling = 0o700
	default:
		return perm
	}
	if perm&^ceiling != 0 {
		return ceiling
	}
	return perm
}

// Nothing on Windows: the profile's ACL is out of scope.
func (a *Agent) tightenCursor() {
	if a.Goos != "linux" && a.Goos != "darwin" {
		return
	}
	if a.cursorFolder == "" {
		return
	}
	a.tightenPath(a.cursorFolder)
	a.tightenPath(filepath.Join(a.cursorFolder, cliConfigName))
}

func (a *Agent) tightenPath(path string) {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return
		}
		a.journal("permissions on %s not checked (%v)", path, err)
		return
	}
	before := info.Mode().Perm()
	wanted := wantedRights(path, info.Mode())
	if wanted == before {
		return
	}
	if err := os.Chmod(path, wanted); err != nil {
		a.journal("permissions on %s not tightened (%04o → %04o): %v", path, before, wanted, err)
		return
	}
	a.journal("permissions on %s tightened (%04o → %04o)", path, before, wanted)
}
