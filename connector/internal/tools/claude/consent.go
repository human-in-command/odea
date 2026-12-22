// The consent Claude Code asks for before it can be launched without permission
// prompts (contract.AsksLaunchConsent): `claude --bg --permission-mode
// bypassPermissions` refuses until `skipDangerousModePermissionPrompt` is true
// in the user settings, in an administrator's settings, or in the folder's
// `.claude/settings.local.json`. The project's shared `.claude/settings.json`
// and `--settings` do not count (measured on 2.1.356).
package claude

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
	"odea/shared/apiv3"
)

const (
	consentKey = "skipDangerousModePermissionPrompt"
	// formerConsentKey: where earlier versions recorded it, in the global file.
	formerConsentKey = "bypassPermissionsModeAccepted"
	bypassMode       = "bypassPermissions"
)

// keyReading: what one file says of a consent key. Only keyAbsent allows
// saying that the consent is missing.
type keyReading int

const (
	keyAbsent keyReading = iota // no file, or a readable one without the key
	keyTrue
	keyDoubt // unreadable, not a JSON object, or another value
)

func readConsentKey(file, key string) keyReading {
	raw, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return keyAbsent
	}
	var top map[string]json.RawMessage
	if err != nil || json.Unmarshal(raw, &top) != nil || top == nil {
		return keyDoubt
	}
	value, found := top[key]
	switch {
	case !found:
		return keyAbsent
	case string(value) == "true":
		return keyTrue
	}
	return keyDoubt
}

func managedSettingsDir() string {
	switch runtime.GOOS {
	case "windows":
		return `C:\Program Files\ClaudeCode`
	case "darwin":
		return "/Library/Application Support/ClaudeCode"
	}
	return "/etc/claude-code"
}

// managedFiles: the administrator's settings file and its drop-ins; doubt is
// true when the drop-in directory cannot be listed.
func (c *Claude) managedFiles() (files []string, doubt bool) {
	if c.managedDir == "" {
		return nil, false
	}
	files = []string{filepath.Join(c.managedDir, "managed-settings.json")}
	dropIns := filepath.Join(c.managedDir, "managed-settings.d")
	entries, err := os.ReadDir(dropIns)
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".json" {
			files = append(files, filepath.Join(dropIns, e.Name()))
		}
	}
	return files, err != nil && !errors.Is(err, fs.ErrNotExist)
}

// consentEnv: the environment of a launched session, which decides the files
// read.
func consentEnv(extra map[string]string) []string { return BgLaunchEnv(os.Environ(), extra) }

// LaunchConsent: contract.AsksLaunchConsent.
func (c *Claude) LaunchConsent(permission string, extra map[string]string, folder string) *apiv3.LaunchConsent {
	if permission != bypassMode {
		return nil
	}
	env := consentEnv(extra)
	files, doubt := c.managedFiles()
	files = append(files, filepath.Join(configFolderOf(env), "settings.json"))
	if folder != "" {
		files = append(files, filepath.Join(folder, ".claude", "settings.local.json"))
		if root := machine.WorkRoot(folder); root != "" {
			files = append(files, filepath.Join(root, ".claude", "settings.local.json"))
		}
	}
	consent := func(s apiv3.LaunchConsentState) *apiv3.LaunchConsent {
		return &apiv3.LaunchConsent{Kind: apiv3.LaunchConsentUnpromptedActions, State: s}
	}
	for _, f := range files {
		switch readConsentKey(f, consentKey) {
		case keyTrue:
			return consent(apiv3.LaunchConsentGiven)
		case keyDoubt:
			doubt = true
		}
	}
	// The former key alone is still accepted by Claude Code: say nothing.
	if doubt || readConsentKey(ConfigFile(env), formerConsentKey) != keyAbsent {
		return nil
	}
	return consent(apiv3.LaunchConsentRequired)
}

// GrantLaunchConsent: contract.AsksLaunchConsent. Adds the only key to the user
// settings, keeping the others in their order, after a backup; an invalid file
// is never touched.
func (c *Claude) GrantLaunchConsent(permission string, extra map[string]string) (string, error) {
	if permission != bypassMode {
		return "", contract.NewRefusal("launches in %s mode need no consent", permission)
	}
	file := filepath.Join(configFolderOf(consentEnv(extra)), "settings.json")
	target := file
	if resolved, err := filepath.EvalSymlinks(file); err == nil {
		target = resolved
	} else if _, err := os.Lstat(file); err == nil {
		return "", contract.NewRefusal("%s is a link that cannot be followed: nothing written", file)
	}
	raw, err := os.ReadFile(target)
	exists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", contract.NewFailure("cannot read %s: %v", file, err)
	}
	root, expected := newOrderedObj(), newOrderedObj()
	mode := fs.FileMode(0o600)
	if exists {
		if root, expected, err = readRoot(raw); err != nil {
			return "", contract.NewRefusal("%s: %v", file, err)
		}
		if st, err := os.Stat(target); err == nil {
			mode = st.Mode().Perm()
		}
	}
	if root.Has(consentKey) {
		if root.Get(consentKey) == true {
			return "consent already recorded in " + file, nil
		}
		return "", contract.NewRefusal("%s already sets %s to another value: nothing written", file, consentKey)
	}
	root.Set(consentKey, true)
	expected.Set(consentKey, true)
	writing := []byte(ClaudeJSON(root) + "\n")
	if reread, err := parseOrderedJSON(writing); err != nil || !sameOrderedContents(reread, expected) {
		return "", contract.NewFailure("%s: planned write does not match original content plus consent: nothing written", file)
	}
	saved := ""
	if exists {
		places, err := state.Here()
		if err == nil {
			saved, err = machine.Backup(target, places.Backups)
		}
		if err != nil {
			return "", contract.NewFailure("cannot back up %s (%v): nothing written", file, err)
		}
	}
	// Claude Code may have rewritten the file meanwhile.
	if now, err := os.ReadFile(target); (err == nil) != exists || !bytes.Equal(now, raw) {
		return "", contract.NewFailure("%s changed while being edited: nothing written, try again", file)
	}
	if err := machine.WriteAtomic(target, writing, mode); err != nil {
		return "", contract.NewFailure("cannot write %s: %v", file, err)
	}
	if readConsentKey(target, consentKey) != keyTrue {
		return "", contract.NewFailure("%s re-read after write: the consent is missing", file)
	}
	detail := "consent recorded in " + file
	if saved != "" {
		detail += ", backup " + saved
	}
	return detail, nil
}

var _ contract.AsksLaunchConsent = (*Claude)(nil)
