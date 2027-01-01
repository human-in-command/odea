package machine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"odea/connector/internal/config"
)

// ErrNoServiceManager: the service cannot be declared because the machine has no service manager to
// declare it to (Linux: no systemd user manager, systemctl not on PATH, as in a container).
var ErrNoServiceManager = errors.New("no service manager: systemctl not found")

var timestampFormat = func() string { return time.Now().Format("20060102-150405") }

// Written to a temporary file in the same folder, then renamed: a reader never sees a half-written file.
func WriteAtomic(path string, body []byte, mode os.FileMode) error {
	if strings.TrimSpace(path) == "" || filepath.Clean(path) == "." {
		return fmt.Errorf("atomic write: invalid path %q", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// Unique per write, not per process: two concurrent writes of one file stole each other's temporary file (Gemini state was lost once).
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(body); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func Copy(src, dst string) error {
	st, err := os.Stat(src)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return WriteAtomic(dst, b, st.Mode().Perm())
}

// The copy is dated and never overwrites an earlier backup.
func Backup(path, folder string) (string, error) {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", err
	}
	base := strings.TrimPrefix(filepath.Base(path), ".")
	if p := filepath.Base(filepath.Dir(path)); p != "" && p != "." && p != "/" {
		base = strings.TrimPrefix(p, ".") + "-" + base
	}
	dst := filepath.Join(folder, base+"."+timestampFormat())
	for n := 2; ; n++ {
		if _, err := os.Lstat(dst); os.IsNotExist(err) {
			break
		}
		dst = filepath.Join(folder, fmt.Sprintf("%s.%s-%d", base, timestampFormat(), n))
	}
	return dst, Copy(path, dst)
}

func writeIfChanged(path, text, backups string, mode os.FileMode) (bool, error) {
	if b, err := os.ReadFile(path); err == nil {
		if string(b) == text {
			return false, nil
		}
		if _, err := Backup(path, backups); err != nil {
			return false, err
		}
	}
	return true, WriteAtomic(path, []byte(text), mode)
}

// Lstat: a link counts as existing and is never followed (IsRegularFile follows links).
func Exists(p string) bool { _, err := os.Lstat(p); return err == nil }

// WithoutActivation: ODEA_NO_SYSTEMCTL=1 (no service manager called:
// systemctl, launchctl, schtasks; only the declaration file is written).
func WithoutActivation() bool { return config.Read().NoSystemctl }
