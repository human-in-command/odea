// Package state holds the paths of the machine folder, `~/.odea/`. Nothing is
// created here: the folder is set up by `odea installer`.
package state

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"

	"odea/connector/internal/machine"
)

// MaxSocket: maximum length of the path of an AF_UNIX socket (macOS: 104
// bytes, sun_path; Linux: 108). Beyond it, we refuse to start, with no
// fallback elsewhere.
func MaxSocket(goos string) int {
	switch goos {
	case "darwin", "freebsd", "openbsd", "netbsd":
		return 104
	default:
		return 108
	}
}

type Paths struct {
	Folder      string
	Bin         string
	Binary      string
	Previous    string
	New         string
	Token       string
	LegacyToken string
	Config      string
	Run         string
	Socket      string
	State       string
	Deliveries  string
	Off         string
	Update      string
	Lock        string
	French      string
	Catalog     string
	Secrets     string
	Journal     string
	Backups     string
}

// The legacy directory is used only when it exists and the canonical one does
// not, so that existing hosts keep their active sockets and locks in place.
func resolveDir(canonical, legacy string) string {
	if st, err := os.Stat(canonical); err == nil && st.IsDir() {
		return canonical
	}
	if st, err := os.Stat(legacy); err == nil && st.IsDir() {
		return legacy
	}
	return canonical
}

func For(home, goos string) Paths {
	return forDir(home, goos, ".odea", "odea")
}

func forDir(home, goos, folderName, binBase string) Paths {
	d := filepath.Join(home, folderName)
	exe := binBase
	if goos == "windows" {
		exe = binBase + ".exe"
	}
	bin := filepath.Join(d, "bin")
	stateDir := resolveDir(filepath.Join(d, "state"), filepath.Join(d, "etat"))
	logsDir := resolveDir(filepath.Join(d, "logs"), filepath.Join(d, "journal"))
	backupsDir := resolveDir(filepath.Join(d, "backups"), filepath.Join(d, "sauvegardes"))
	return Paths{
		Folder:      d,
		Bin:         bin,
		Binary:      filepath.Join(bin, exe),
		Previous:    filepath.Join(bin, exe+".precedent"),
		New:         filepath.Join(bin, exe+".nouveau"),
		Token:       filepath.Join(d, "token"),
		LegacyToken: filepath.Join(d, "jeton"),
		Config:      filepath.Join(d, "config.json"),
		Run:         filepath.Join(d, "run"),
		Socket:      filepath.Join(d, "run", binBase+".sock"),
		State:       stateDir,
		Deliveries:  filepath.Join(stateDir, "livraisons.json"),
		Off:         filepath.Join(stateDir, "off"),
		Update:      filepath.Join(stateDir, "maj.json"),
		Lock:        filepath.Join(stateDir, "connecteur.lock"),
		French:      filepath.Join(stateDir, "french_aliases.json"),
		Catalog:     filepath.Join(stateDir, "catalog.json"),
		Secrets:     filepath.Join(stateDir, "session_secrets.json"),
		Journal:     filepath.Join(logsDir, binBase+".log"),
		Backups:     backupsDir,
	}
}

var (
	testHomeOnce sync.Once
	testHomeDir  string
	testHomeErr  error
)

func Here() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, err
	}
	if testing.Testing() && !underTempDir(home) {
		testHomeOnce.Do(func() {
			testHomeDir, testHomeErr = os.MkdirTemp("", "odea-test-state-*")
		})
		if testHomeErr != nil {
			return Paths{}, testHomeErr
		}
		return For(testHomeDir, runtime.GOOS), nil
	}
	return For(home, runtime.GOOS), nil
}

func underTempDir(p string) bool {
	tmp := filepath.Clean(os.TempDir())
	clean := filepath.Clean(p)
	return clean == tmp || strings.HasPrefix(clean, tmp+string(filepath.Separator))
}

var ErrSocketTooLong = errors.New("socket path too long for this platform")

func (c Paths) CheckSocket(goos string) error {
	if len(c.Socket) >= MaxSocket(goos) {
		return ErrSocketTooLong
	}
	return nil
}

func (c Paths) Present() bool {
	st, err := os.Stat(c.Folder)
	return err == nil && st.IsDir()
}

// Machines enrolled before the rename keep their token under the legacy name.
func (c Paths) ExistingToken() string {
	if machine.Exists(c.Token) {
		return c.Token
	}
	if c.LegacyToken != "" && machine.Exists(c.LegacyToken) {
		return c.LegacyToken
	}
	return c.Token
}

func StateDir() string {
	c, err := Here()
	if err != nil {
		return filepath.Join(os.TempDir(), "odea-state")
	}
	return c.State
}

var reSafe = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// Safe lives in `state`, a leaf package: `delivery` and `internal/shim` can both
// import it without a cycle, which they could not do through each other.
func Safe(name string) string { return reSafe.ReplaceAllString(name, "_") }

func OffDir() string { return filepath.Join(machine.Expand(StateDir()), "off") }

func Unsubscribed(key string) bool {
	if key == "" {
		return false
	}
	return machine.IsRegularFile(filepath.Join(OffDir(), Safe(key)))
}
