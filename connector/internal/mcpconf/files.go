package mcpconf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	out, code, stderr, err := runGit(folder)
	if err != nil {
		return err
	}
	if code != 0 {
		if notGitRepo(code, stderr) {
			return nil
		}
		return fmt.Errorf("git exited with code %d", code)
	}
	common := strings.TrimSpace(out)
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
	fileHandle, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = fileHandle.Write(buf.Bytes())
	if cerr := fileHandle.Close(); err == nil {
		err = cerr
	}
	return err
}

// gitRunner runs `git rev-parse --git-common-dir` in folder and returns its
// stdout, exit code and stderr (C locale). err is set only when git could not
// be run or did not finish in time.
type gitRunner func(folder string) (stdout string, exitCode int, stderr string, err error)

// runGit is replaced by tests: a unit test starts no process.
var runGit gitRunner = realGit

func realGit(folder string) (string, int, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", folder, "rev-parse", "--path-format=absolute", "--git-common-dir")
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "LC_ALL=C")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return string(out), ee.ExitCode(), stderr.String(), nil
	}
	return string(out), 0, stderr.String(), err
}

// notGitRepo reports whether git's own refusal says the folder is outside any
// repository (exit status 128 with the C-locale "not a git repository").
func notGitRepo(exitCode int, stderr string) bool {
	return exitCode == 128 && strings.Contains(stderr, "not a git repository")
}

func wholeLine(data []byte, line string) bool {
	for _, entry := range bytes.Split(data, []byte("\n")) {
		if string(bytes.TrimSpace(entry)) == line {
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

func IsSymlink(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && fi.Mode()&os.ModeSymlink != 0
}

// ReadCursorDoc reads a `.cursor/mcp.json` document from path, bounded by MaxFileSize.
func ReadCursorDoc(path string) (CursorDoc, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return CursorDoc{}, err
	}
	if len(raw) > MaxFileSize {
		return CursorDoc{}, errors.New("too large")
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(raw, &top) != nil || top == nil {
		return CursorDoc{}, errors.New("unreadable")
	}
	var doc CursorDoc
	doc.Mark, _ = jsonString(top[CursorMarkKey])
	doc.LegacyMark, _ = jsonString(top["agoraMcp"])
	if serversRaw, ok := top["mcpServers"]; ok && !isJSONNull(serversRaw) {
		_ = json.Unmarshal(serversRaw, &doc.Servers)
	}
	return doc, nil
}

// WriteObject atomically writes value as indented JSON with mode 0600, through a
// unique temporary file of the same directory.
func WriteObject(path string, value any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return err
	}
	tmpFile, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := tmpFile.Name()
	_, err = tmpFile.Write(buf.Bytes())
	if cerr := tmpFile.Close(); err == nil {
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
