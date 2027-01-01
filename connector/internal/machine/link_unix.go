//go:build !windows

package machine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"odea/connector/internal/config"
)

// A `!windows` file cannot name the `darwin` type (darwin build only), so the platform methods sit in linux.go and darwin.go.
type unixLink struct{}

func agoraBinaryName() string { return "odea" }

func linkDir() string {
	if d := config.Read().BinDir; d != "" {
		return d
	}
	return filepath.Join(PersonalFolder(), ".local", "bin")
}

type linkInfo struct {
	Path   string
	Target string
	Exists bool
}

func readAgoraLink() linkInfo {
	l := linkInfo{Path: filepath.Join(linkDir(), agoraBinaryName())}
	if st, err := os.Lstat(l.Path); err == nil {
		l.Exists = true
		if st.Mode()&os.ModeSymlink != 0 {
			l.Target, _ = os.Readlink(l.Path)
		}
	}
	return l
}

// Only a link to an Odea `odea` command is replaceable (ours, or an older one under an `odea` folder): any other program is never touched.
func isAgoraLink(target string) bool {
	base := filepath.Base(target)
	return (base == "odea" || base == "odea.exe") && strings.Contains(filepath.Base(filepath.Dir(target)), "odea") ||
		strings.Contains(target, filepath.Join(".odea", "bin"))
}

func dansPath(d string) bool {
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.Clean(p) == filepath.Clean(d) {
			return true
		}
	}
	return false
}

func (unixLink) Location() string { return readAgoraLink().Path }

func (unixLink) Install(binary string) (string, error) {
	l := readAgoraLink()
	legacy := l.Target
	if l.Exists {
		if l.Target == "" {
			return fmt.Sprintf("link: %s is another program, left untouched", l.Path), nil
		}
		if l.Target == binary {
			return fmt.Sprintf("link: already in place (%s → %s)", l.Path, binary), nil
		}
		if !isAgoraLink(l.Target) {
			return fmt.Sprintf("link: %s points to another program (%s), left untouched", l.Path, l.Target), nil
		}
		if err := os.Remove(l.Path); err != nil {
			return "", err
		}
	}
	if err := os.MkdirAll(filepath.Dir(l.Path), 0o755); err != nil {
		return "", err
	}
	if err := os.Symlink(binary, l.Path); err != nil {
		return "", err
	}
	line := fmt.Sprintf("link: %s → %s", l.Path, binary)
	if legacy != "" {
		line += " (replaces " + legacy + ")"
	}
	if !dansPath(filepath.Dir(l.Path)) {
		line += fmt.Sprintf("; %s is not in PATH (the shim adds it to every Claude Code session)", filepath.Dir(l.Path))
	}
	return line, nil
}

func (unixLink) Remove(binary string) (string, error) {
	l := readAgoraLink()
	if l.Exists && l.Target != binary {
		return fmt.Sprintf("link: %s does not point to %s, left untouched", l.Path, binary), nil
	}
	if l.Exists {
		if err := os.Remove(l.Path); err != nil {
			return "", err
		}
	}
	return "link: " + l.Path + " removed", nil
}

func (unixLink) Verify(binary string) string {
	l := readAgoraLink()
	if l.Target == binary {
		return ""
	}
	if !l.Exists {
		return l.Path + " missing"
	}
	return fmt.Sprintf("%s points to %q", l.Path, l.Target)
}
