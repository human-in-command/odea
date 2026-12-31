// `claude --bg` refuses a directory Claude Code never approved: the key `projects[<dir>].hasTrustDialogAccepted` (Claude Code 2.1.291, resolved path) sits in its global file.
// The write takes Claude Code's `<file>.lock` (stale after 10 s) and keeps its format: live processes re-read the file under that lock.
package claude

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

// staleLock: proper-lockfile's default `stale`, as Claude Code uses it. lockWait: how long to wait for
// a lock a Claude process holds.
const staleLock = 10 * time.Second

var lockWait = 5 * time.Second

func envValue(env []string, name string) string {
	v := ""
	for _, kv := range env {
		k, val, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if k == name || (runtime.GOOS == "windows" && strings.EqualFold(k, name)) {
			v = val
		}
	}
	return v
}

func ConfigFile(env []string) string {
	cd := envValue(env, "CLAUDE_CONFIG_DIR")
	home := homeOf(env)
	confFolder := configFolderOf(env)
	if old := filepath.Join(confFolder, ".config.json"); exists(old) {
		return old
	}
	base := home
	if cd != "" {
		base = machine.Expand(cd)
	}
	suffix := ""
	if envValue(env, "CLAUDE_CODE_CUSTOM_OAUTH_URL") != "" {
		suffix = "-custom-oauth"
	}
	return filepath.Join(base, ".claude"+suffix+".json")
}

func homeOf(env []string) string {
	name := "HOME"
	if runtime.GOOS == "windows" {
		name = "USERPROFILE"
	}
	if home := envValue(env, name); home != "" {
		return home
	}
	return machine.PersonalFolder()
}

func configFolderOf(env []string) string {
	if cd := envValue(env, "CLAUDE_CONFIG_DIR"); cd != "" {
		return machine.Expand(cd)
	}
	return filepath.Join(homeOf(env), ".claude")
}

// The key Claude Code looks the trust up under: links resolved (its cwd is physical), forward
// slashes on Windows.
func ProjectKey(folder string) string {
	p := filepath.Clean(folder)
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return filepath.ToSlash(p)
}

// Claude Code's lock on its configuration file (`<file>.lock`, a directory). A lock older than
// 10 s is stale and taken over, as Claude Code does.
func takeLock(file string) (func(), error) {
	v := file + ".lock"
	end := time.Now().Add(lockWait)
	for {
		err := os.Mkdir(v, 0o777)
		if err == nil {
			return func() { _ = os.Remove(v) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("lock %s: %w", v, err)
		}
		if st, e := os.Stat(v); e == nil && time.Since(st.ModTime()) > staleLock {
			_ = os.Remove(v)
			continue
		}
		if time.Now().After(end) {
			return nil, fmt.Errorf("lock %s held by a Claude process for more than %s", v, lockWait)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// The DIRECTORY must have been validated by the caller.
func ApproveFolder(file, folder string) (key string, written bool, err error) {
	key = ProjectKey(folder)
	if !filepath.IsAbs(folder) {
		return key, false, fmt.Errorf("non-absolute folder: %s", folder)
	}
	if IsApproved(key, Projects(file)) {
		return key, false, nil
	}
	target := file
	if r, e := filepath.EvalSymlinks(file); e == nil {
		target = r // Claude Code writes through a link (allowSymlink)
	}
	released, err := takeLock(file)
	if err != nil {
		return key, false, err
	}
	defer released()
	raw, err := os.ReadFile(target)
	if err != nil {
		return key, false, fmt.Errorf("reading %s: %w", file, err)
	}
	st, err := os.Stat(target)
	if err != nil {
		return key, false, err
	}
	// The guard bears on the CONTENT, not the bytes: a file rewritten by a third party (\uXXXX accents,
	// another indentation) can still be approved. The planned write, read back, must be the original
	// object plus only the added key.
	root, expected, err := readRoot(raw)
	if err != nil {
		return key, false, fmt.Errorf("%s : %v", file, err)
	}
	if IsApproved(key, projectsFromOrdered(root.Get("projects"))) { // set by a Claude process in the meantime
		return key, false, nil
	}
	if err := placeApproval(root, key); err != nil {
		return key, false, fmt.Errorf("%s : %v", file, err)
	}
	if err := placeApproval(expected, key); err != nil {
		return key, false, fmt.Errorf("%s : %v", file, err)
	}
	writing := []byte(ClaudeJSON(root))
	if reread, err := parseOrderedJSON(writing); err != nil || !sameOrderedContents(reread, expected) {
		return key, false, fmt.Errorf("%s: planned write does not match original content plus approval: nothing written", file)
	}
	if err := replace(target, writing, st.Mode().Perm()); err != nil {
		return key, false, err
	}
	after, err := os.ReadFile(target)
	if err != nil {
		return key, false, fmt.Errorf("%s re-read after write: %w", file, err)
	}
	if v, err := parseOrderedJSON(after); err != nil || !sameOrderedContents(v, expected) || !IsApproved(key, Projects(target)) {
		return key, false, fmt.Errorf("%s re-read after write: approval for %s is missing, or content changed", file, key)
	}
	return key, true, nil
}

func projectsFromOrdered(v any) map[string]projectTrust {
	po, ok := v.(*orderedObj)
	if !ok || po == nil {
		return nil
	}
	out := make(map[string]projectTrust, po.Len())
	for _, k := range po.Keys() {
		if eo, ok := po.Get(k).(*orderedObj); ok && eo != nil {
			if b, ok := eo.Get("hasTrustDialogAccepted").(bool); ok && b {
				out[k] = projectTrust{HasTrustDialogAccepted: true}
			}
		}
	}
	return out
}

// Read twice, into two independent objects: one is written, the other says what the file must
// contain afterwards. Refuses what a rewrite would alter: non-UTF-8 bytes, a lone \uD800-\uDFFF
// surrogate (the decoder would replace it silently).
func readRoot(raw []byte) (root, copied *orderedObj, err error) {
	if !lossless(raw) {
		return nil, nil, errors.New("contains invalid UTF-8 or lone \\u surrogate: nothing written")
	}
	v, e1 := parseOrderedJSON(raw)
	w, e2 := parseOrderedJSON(raw)
	root, _ = v.(*orderedObj)
	copied, _ = w.(*orderedObj)
	if e1 != nil || e2 != nil || root == nil || copied == nil {
		return nil, nil, errors.New("unreadable (not a JSON object)")
	}
	return root, copied, nil
}

func placeApproval(root *orderedObj, key string) error {
	projects := root.Get("projects")
	if projects == nil {
		projects = newOrderedObj()
		root.Set("projects", projects)
	}
	po, ok := projects.(*orderedObj)
	if !ok || po == nil {
		return errors.New("\"projects\" is not an object")
	}
	entry := po.Get(key)
	if entry == nil {
		entry = newOrderedObj()
		po.Set(key, entry)
	}
	eo, ok := entry.(*orderedObj)
	if !ok || eo == nil {
		return fmt.Errorf("entry %s is not an object", key)
	}
	eo.Set("hasTrustDialogAccepted", true)
	return nil
}

func lossless(raw []byte) bool {
	if !utf8.Valid(raw) {
		return false
	}
	hex4 := func(i int) (rune, bool) {
		if i+6 > len(raw) || raw[i] != '\\' || raw[i+1] != 'u' {
			return 0, false
		}
		n, err := strconv.ParseUint(string(raw[i+2:i+6]), 16, 16)
		return rune(uint16(n)), err == nil
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' {
			continue
		}
		if i+1 < len(raw) && raw[i+1] != 'u' {
			i++
			continue
		}
		r, ok := hex4(i)
		if !ok {
			continue
		}
		switch {
		case r >= 0xd800 && r <= 0xdbff:
			b, ok := hex4(i + 6)
			if !ok || b < 0xdc00 || b > 0xdfff {
				return false
			}
			i += 11
		case r >= 0xdc00 && r <= 0xdfff:
			return false
		default:
			i += 5
		}
	}
	return true
}

func replace(target string, contents []byte, mode fs.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".odea-*")
	if err != nil {
		return fmt.Errorf("temp file next to %s: %w", target, err)
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmp)
		}
	}()
	if err := f.Chmod(mode); err != nil && runtime.GOOS != "windows" {
		f.Close()
		return fmt.Errorf("permissions de %s : %w", tmp, err)
	}
	if _, err := f.Write(contents); err != nil {
		f.Close()
		return fmt.Errorf("writing %s: %w", tmp, err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return fmt.Errorf("writing %s: %w", tmp, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, target); err != nil {
		return fmt.Errorf("renaming to %s: %w", target, err)
	}
	ok = true
	return nil
}

func (c *Claude) approveForLaunch(folder string, env []string) (string, error) {
	file := ConfigFile(env)
	if !exists(file) {
		return "", contract.NewFailure("cannot approve folder for Claude Code: %s missing (run claude once on this machine)", file)
	}
	key, written, err := ApproveFolder(file, folder)
	if err != nil {
		c.journal("approval of %s refused: %v", key, err)
		return "", contract.NewFailure("cannot approve folder for Claude Code: %v", err)
	}
	if !written {
		return "", nil
	}
	c.journal("folder approved for Claude Code: %s (%s)", key, file)
	pause(trustRereadDelay)
	return "folder approved for Claude Code: " + key, nil
}

// `claude --bg` hands the session to a spare daemon that keeps the config in memory: a trust written
// just before is not seen yet, and the session skips its hooks.
// Measured (CLI 2.1.327): without a delay 2 sessions of 3 stay silent; 0.5 s to 3 s all work.
const trustRereadDelay = 2 * time.Second

var pause = time.Sleep
