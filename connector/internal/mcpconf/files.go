package mcpconf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ExcludeGitPath adds relPath (for example `.cursor/mcp.json`) to the common
// repository's `.git/info/exclude` (a worktree shares that of its main repo).
// An approved folder that is not a git repository has nothing to exclude from:
// that case alone is not an error; every other git failure is.
func ExcludeGitPath(folder, relPath string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", folder, "rev-parse", "--path-format=absolute", "--git-common-dir")
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	cmd.Env = append(cmd.Env, "LC_ALL=C")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if notGitRepo(err, stderr.String()) {
			return nil
		}
		return err
	}
	common := strings.TrimSpace(string(out))
	if common == "" || !filepath.IsAbs(common) {
		return errors.New("git project not found")
	}
	info := filepath.Join(common, "info")
	path := filepath.Join(info, "exclude")
	if IsSymlink(info) || IsSymlink(path) {
		return errors.New("symlink")
	}
	if err := os.MkdirAll(info, 0o755); err != nil {
		return err
	}
	current, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if wholeLine(current, relPath) {
		return nil
	}
	var buf bytes.Buffer
	if len(current) > 0 && !bytes.HasSuffix(current, []byte("\n")) {
		buf.WriteByte('\n')
	}
	buf.WriteString("# odea\n" + relPath + "\n")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(buf.Bytes())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// notGitRepo reports whether git's own refusal says the folder is outside any
// repository (exit status 128 with the C-locale "not a git repository").
func notGitRepo(err error, stderr string) bool {
	var ee *exec.ExitError
	return errors.As(err, &ee) && ee.ExitCode() == 128 &&
		strings.Contains(stderr, "not a git repository")
}

func wholeLine(b []byte, line string) bool {
	for _, l := range bytes.Split(b, []byte("\n")) {
		if string(bytes.TrimSpace(l)) == line {
			return true
		}
	}
	return false
}

// FilePresent reports whether path exists and is not a directory.
func FilePresent(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && !fi.IsDir()
}

// IsSymlink reports whether path is a symbolic link.
func IsSymlink(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && fi.Mode()&os.ModeSymlink != 0
}

// ReadCursorDoc reads a `.cursor/mcp.json` document from path, bounded by MaxFileSize.
func ReadCursorDoc(path string) (CursorDoc, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return CursorDoc{}, err
	}
	if len(b) > MaxFileSize {
		return CursorDoc{}, errors.New("too large")
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(b, &top) != nil || top == nil {
		return CursorDoc{}, errors.New("unreadable")
	}
	var doc CursorDoc
	doc.Mark, _ = jsonString(top[CursorMarkKey])
	doc.LegacyMark, _ = jsonString(top["agoraMcp"])
	if raw, ok := top["mcpServers"]; ok && !isJSONNull(raw) {
		_ = json.Unmarshal(raw, &doc.Servers)
	}
	return doc, nil
}

// WriteObject atomically writes v as indented JSON with mode 0600, through a
// unique temporary file of the same directory.
func WriteObject(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(buf.Bytes())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, 0o600)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
