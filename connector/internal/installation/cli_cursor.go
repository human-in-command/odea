package installation

// cursor-agent, run with -p, refuses `odea` unless `Shell(odea)` is in permissions.allow.
// Only the installation reads cli-config.json (it holds a token, `authInfo`): it adds or
// removes that one entry, never displays the content, and keeps the other fields as they are.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"odea/connector/internal/machine"
	"odea/connector/internal/tools/cursor"
)

// agoraShellPermission: the exact entry of `permissions.allow`. Another
// string (`Shell(agora-autre)`, a different case) is not ours.
const agoraShellPermission = "Shell(odea)"

var (
	errPermissionsNotObject = errors.New("`permissions` is not an object, nothing written")
	errAllowNotList         = errors.New("`permissions.allow` is not a list, nothing written")
	errRestNotIntact        = errors.New("a field other than permissions.allow would change, nothing written")
	errWriteAfterBackup     = errors.New("write failed after backup")
)

func CLIConfigPath(home, goos string) string {
	if goos == "windows" {
		return strings.TrimRight(home, `\`) + `\.cursor\cli-config.json`
	}
	return filepath.Join(home, ".cursor", "cli-config.json")
}

func machineCLIConfigPath() (string, error) {
	h := home()
	if h == "" {
		return "", errors.New("home directory not found")
	}
	return CLIConfigPath(h, runtime.GOOS), nil
}

func MergeCLIPermission(path, backups string) (string, error) {
	return editCLIPermission(path, backups, true)
}

func RemoveCLIPermission(path, backups string) (string, error) {
	return editCLIPermission(path, backups, false)
}

func RemoveMachinePermission(backups string) (string, error) {
	path, err := machineCLIConfigPath()
	if err != nil {
		return "", err
	}
	return RemoveCLIPermission(path, backups)
}

func CLIPermissionState(path string) string {
	root, exists, err := readCLIConfig(path)
	if err != nil {
		return "unreadable"
	}
	if !exists {
		return path + " missing"
	}
	if hasPermission(root) {
		return "in place"
	}
	return "to install"
}

func (in *installation) setCLIPermission(retained map[string]bool) (string, error) {
	path, err := machineCLIConfigPath()
	if err != nil {
		return "", err
	}
	if retained[cursor.AgentTool] {
		return MergeCLIPermission(path, in.c.Backups)
	}
	return RemoveCLIPermission(path, in.c.Backups)
}

// An unreadable or malformed file only warns: the installation goes on. Only a failed
// write after the backup is fatal.
func permissionFollowUp(l string, err error) (line string, fatal error) {
	if err == nil {
		return l, nil
	}
	if errors.Is(err, errWriteAfterBackup) {
		return "", err
	}
	return fmt.Sprintf("permission %s: %s; add `Shell(odea)` manually", cursor.AgentTool, err.Error()), nil
}

func CLIPermissionStateLine() string {
	path, err := machineCLIConfigPath()
	if err != nil {
		return "permission " + cursor.AgentTool + " : " + err.Error()
	}
	return "permission " + cursor.AgentTool + " : " + CLIPermissionState(path)
}

func editCLIPermission(path, backups string, put bool) (string, error) {
	root, exists, err := readCLIConfig(path)
	if err != nil {
		return "", err
	}
	if !exists && !put {
		return "", nil
	}
	othersBefore := fingerprintExcept(root, "permissions")
	existingPerm := root.Has("permissions")
	permOthersBefore := ""
	if existingPerm {
		perm := newOrderedObject()
		if err := json.Unmarshal(root.Get("permissions"), perm); err != nil {
			return "", fmt.Errorf("%s : %w", path, errPermissionsNotObject)
		}
		permOthersBefore = fingerprintExcept(perm, "allow")
	}
	change, err := decidePermission(root, put)
	if err != nil {
		return "", fmt.Errorf("%s : %w", path, err)
	}
	if !change {
		if put {
			return fmt.Sprintf("permission %s: already in place (%s)", cursor.AgentTool, path), nil
		}
		return fmt.Sprintf("permission %s: nothing to remove (%s)", cursor.AgentTool, path), nil
	}
	if err := restIsIntact(root, othersBefore, permOthersBefore, existingPerm); err != nil {
		return "", fmt.Errorf("%s : %w", path, err)
	}
	mode := os.FileMode(0o600)
	if exists {
		st, err := os.Stat(path)
		if err != nil {
			return "", fmt.Errorf("%s : %w", path, err)
		}
		mode = st.Mode().Perm()
	}
	saved, err := writeCLIConfig(path, backups, exists, root, mode)
	if err != nil {
		return "", err
	}
	if err := rereadPermission(path, othersBefore, permOthersBefore, existingPerm, put); err != nil {
		return "", fmt.Errorf("%w : %v", errWriteAfterBackup, err)
	}
	what := "Shell(odea) added"
	if !put {
		what = "Shell(odea) removed"
	}
	l := fmt.Sprintf("permission %s: %s (%s)", cursor.AgentTool, what, path)
	if saved != "" {
		l += ", backup " + saved
	}
	return l, nil
}

func decidePermission(root *orderedObject, put bool) (bool, error) {
	missingPerm := !root.Has("permissions")
	var perm *orderedObject
	if !missingPerm {
		perm = newOrderedObject()
		if err := json.Unmarshal(root.Get("permissions"), perm); err != nil {
			return false, errPermissionsNotObject
		}
	}
	var allow []json.RawMessage
	allowAbsent := missingPerm || !perm.Has("allow")
	if !allowAbsent {
		if err := json.Unmarshal(perm.Get("allow"), &allow); err != nil || allow == nil {
			return false, errAllowNotList
		}
	}
	if put {
		if isIn(allow) {
			return false, nil
		}
		encoded, err := encodeNoEscapeJSON(agoraShellPermission)
		if err != nil {
			return false, err
		}
		allow = append(append([]json.RawMessage(nil), allow...), encoded)
	} else {
		guard, found := removeFrom(allow)
		if !found {
			return false, nil
		}
		allow = guard
	}
	if missingPerm {
		perm = newOrderedObject()
	}
	if allow == nil {
		allow = []json.RawMessage{}
	}
	rawAllow, err := encodeNoEscapeJSON(allow)
	if err != nil {
		return false, err
	}
	perm.Set("allow", rawAllow)
	rawPerm, err := encodeNoEscapeJSON(perm)
	if err != nil {
		return false, err
	}
	root.Set("permissions", rawPerm)
	return true, nil
}

func hasPermission(root *orderedObject) bool {
	if !root.Has("permissions") {
		return false
	}
	perm := newOrderedObject()
	if err := json.Unmarshal(root.Get("permissions"), perm); err != nil || !perm.Has("allow") {
		return false
	}
	var l []json.RawMessage
	if err := json.Unmarshal(perm.Get("allow"), &l); err != nil {
		return false
	}
	return isIn(l)
}

func isIn(allow []json.RawMessage) bool {
	for _, x := range allow {
		var s string
		if json.Unmarshal(x, &s) == nil && s == agoraShellPermission {
			return true
		}
	}
	return false
}

func removeFrom(allow []json.RawMessage) ([]json.RawMessage, bool) {
	var guard []json.RawMessage
	found := false
	for _, x := range allow {
		var s string
		if json.Unmarshal(x, &s) == nil && s == agoraShellPermission {
			found = true
			continue
		}
		guard = append(guard, x)
	}
	if guard == nil {
		guard = []json.RawMessage{}
	}
	return guard, found
}

func restIsIntact(root *orderedObject, othersBefore, permOthersBefore string, existingPerm bool) error {
	if fingerprintExcept(root, "permissions") != othersBefore {
		return errRestNotIntact
	}
	if !root.Has("permissions") {
		return errRestNotIntact
	}
	perm := newOrderedObject()
	if err := json.Unmarshal(root.Get("permissions"), perm); err != nil {
		return errRestNotIntact
	}
	if existingPerm {
		if fingerprintExcept(perm, "allow") != permOthersBefore {
			return errRestNotIntact
		}
		return nil
	}
	if perm.Len() != 1 || !perm.Has("allow") {
		return errRestNotIntact
	}
	return nil
}

func rereadPermission(path, othersBefore, permOthersBefore string, existingPerm, put bool) error {
	root, exists, err := readCLIConfig(path)
	if err != nil || !exists {
		return fmt.Errorf("%s re-read after write: cannot read", path)
	}
	if err := restIsIntact(root, othersBefore, permOthersBefore, existingPerm); err != nil {
		return fmt.Errorf("%s re-read after write: %w", path, err)
	}
	if put && !hasPermission(root) {
		return fmt.Errorf("%s re-read after write: Shell(odea) is missing", path)
	}
	if !put && hasPermission(root) {
		return fmt.Errorf("%s re-read after write: Shell(odea) is still present", path)
	}
	return nil
}

func readCLIConfig(path string) (*orderedObject, bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return newOrderedObject(), false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("%s : %w", path, err)
	}
	if strings.TrimSpace(string(b)) == "" {
		return newOrderedObject(), true, nil
	}
	obj := newOrderedObject()
	if err := json.Unmarshal(b, obj); err != nil {
		// The parse error can quote the file: we do not return it.
		return nil, true, fmt.Errorf("%s unreadable, nothing written", path)
	}
	return obj, true, nil
}

func writeCLIConfig(path, backups string, exists bool, root *orderedObject, mode os.FileMode) (string, error) {
	body, err := encodeIndentedNoEscapeJSON(root)
	if err != nil {
		return "", err
	}
	saved := ""
	if exists {
		var err error
		saved, err = machine.Backup(path, backups)
		if err != nil {
			return "", fmt.Errorf("cannot back up %s (%v): nothing written", path, err)
		}
	}
	if err := machine.WriteAtomic(path, body, mode); err != nil {
		return "", fmt.Errorf("%w : %s", errWriteAfterBackup, path)
	}
	return saved, nil
}

func fingerprintExcept(o *orderedObject, except string) string {
	n := newOrderedObject()
	if o != nil {
		for _, k := range o.Keys() {
			if k != except {
				n.Set(k, o.Get(k))
			}
		}
	}
	b, _ := encodeNoEscapeJSON(n)
	return string(b)
}
