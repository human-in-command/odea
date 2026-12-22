package mcpconf

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

// CheckGlobalJSONFile audits a tool's global JSON configuration file against
// `allowed` (`allowed_global_mcps`). When `allowed` is nil (option absent),
// auditing is disabled and nil is returned without reading the file. When
// `allowed` is non-nil (including an empty slice `[]string{}`), only server
// names are inspected (values are never read or returned): missing file returns
// nil, while an unreadable file or any active (non-disabled) server outside
// `allowed` returns a deterministic error naming the server(s) and file path.
func CheckGlobalJSONFile(path string, allowed []string, keyPath ...string) error {
	return CheckGlobalFiles([]GlobalFile{{Path: path, KeyPath: keyPath}}, allowed)
}

// GlobalRefusal: the audit of a tool's global MCP configuration refused it
// (a server outside `allowed_global_mcps`, an unreadable or invalid file). The
// refusal recurs unchanged until the file or the allowlist is edited, so it is
// certain by type: delivery gives up on it instead of retrying.
type GlobalRefusal struct{ Reason string }

func (e *GlobalRefusal) Error() string { return e.Reason }

// Deterministic: contract.IsDeterministic.
func (e *GlobalRefusal) Deterministic() bool { return true }

func checkGlobalFile(f GlobalFile, allowed []string) error {
	if allowed == nil || f.Path == "" || len(f.KeyPath) == 0 {
		return nil
	}
	names, err := ReadGlobalServerNames(f)
	if err != nil {
		return err
	}
	return CheckGlobalServers(f.Path, names, allowed)
}

// ReadGlobalServerNames returns the sorted names of active MCP servers under
// f.KeyPath in a JSON file. Missing file → (nil, nil).
func ReadGlobalServerNames(f GlobalFile) ([]string, error) {
	cur, err := readGlobalDoc(f)
	if err != nil || cur == nil {
		return nil, err
	}
	for i, k := range f.KeyPath {
		next, ok := cur[k]
		if !ok || isJSONNull(next) {
			return nil, nil
		}
		var m map[string]json.RawMessage
		if json.Unmarshal(next, &m) != nil || m == nil {
			if i == len(f.KeyPath)-1 {
				return nil, fmt.Errorf("global MCP config %s has non-object %q", f.Path, strings.Join(f.KeyPath, "."))
			}
			return nil, nil
		}
		cur = m
	}
	var names []string
	for name, val := range cur {
		if !switchedOff(f.Format, val) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names, nil
}

// readGlobalDoc reads the top-level object of f; a missing file → (nil, nil).
func readGlobalDoc(f GlobalFile) (map[string]json.RawMessage, error) {
	b, err := os.ReadFile(f.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("cannot read global MCP config %s", f.Path)
	}
	if len(b) > f.maxBytes() {
		return nil, fmt.Errorf("global MCP config %s exceeds %d bytes", f.Path, f.maxBytes())
	}
	if f.Comments {
		b = stripComments(b)
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(b, &doc) != nil || doc == nil {
		return nil, fmt.Errorf("global MCP config %s is not valid JSON", f.Path)
	}
	return doc, nil
}

// switchedOff reports whether the entry says, in the file's own format, that
// the tool does not load it.
func switchedOff(format GlobalFormat, val json.RawMessage) bool {
	var entry struct {
		Disabled bool  `json:"disabled"`
		Enabled  *bool `json:"enabled"`
	}
	if json.Unmarshal(val, &entry) != nil {
		return false
	}
	switch format {
	case FormatDisabledKey:
		return entry.Disabled
	case FormatEnabledKey:
		return entry.Enabled != nil && !*entry.Enabled
	}
	return false
}

func isJSONNull(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) == 0 || bytes.Equal(t, []byte("null"))
}

// CheckGlobalServers verifies that every server in activeNames is listed in
// allowed. When allowed is nil (option absent), auditing is disabled and nil
// is returned. When allowed is non-nil (even empty), every active server not
// in allowed is refused. Pure.
func CheckGlobalServers(path string, activeNames, allowed []string) error {
	if allowed == nil || len(activeNames) == 0 {
		return nil
	}
	allow := make(map[string]bool, len(allowed))
	for _, a := range allowed {
		if s := strings.TrimSpace(a); s != "" {
			allow[s] = true
		}
	}
	var unauthorized []string
	for _, name := range activeNames {
		if !allow[name] {
			unauthorized = append(unauthorized, name)
		}
	}
	if len(unauthorized) == 0 {
		return nil
	}
	slices.Sort(unauthorized)
	if len(unauthorized) == 1 {
		return fmt.Errorf("global MCP server %q in %s is not in allowed_global_mcps: remove it from %s or allow it in the connector config",
			unauthorized[0], path, path)
	}
	return fmt.Errorf("global MCP servers [%s] in %s are not in allowed_global_mcps: remove them from %s or allow them in the connector config",
		strings.Join(unauthorized, ", "), path, path)
}
