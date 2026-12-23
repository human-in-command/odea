package mcpconf

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// CheckGlobalJSONFile audits a tool's global JSON configuration file against
// `allowed` (`allowed_global_mcps`). When `allowed` is nil (option absent),
// auditing is disabled and nil is returned without reading the file. When
// `allowed` is non-nil (including an empty slice `[]string{}`), only server
// names are inspected (values are never read or returned): missing file returns
// nil, while an unreadable file or any active (non-disabled) server outside
// `allowed` returns a GlobalRefusal naming the server(s) and file path.
func CheckGlobalJSONFile(path string, allowed []string, keyPath ...string) error {
	return CheckGlobalFiles([]GlobalFile{{Path: path, KeyPath: keyPath}}, allowed)
}

// GlobalRefusal: the audit of a tool's global MCP configuration refused it
// (a server outside `allowed_global_mcps`, an unreadable or invalid file). The
// machine owner lifts it by editing the file or the allowlist, and every
// attempt reads both again: a delivery keeps its messages and tries later.
type GlobalRefusal struct{ Reason string }

func (e *GlobalRefusal) Error() string { return e.Reason }

// IsGlobalRefusal says whether err, or an error it wraps, is a GlobalRefusal.
func IsGlobalRefusal(err error) bool {
	var e *GlobalRefusal
	return errors.As(err, &e)
}

func checkGlobalFile(f GlobalFile, allowed []string) error {
	if allowed == nil || f.Path == "" || (len(f.KeyPath) == 0 && f.Names == nil) {
		return nil
	}
	names, err := ReadGlobalServerNames(f)
	if err != nil {
		return err
	}
	return CheckGlobalServers(f.Path, names, allowed)
}

// ReadGlobalServerNames returns the sorted names of the active MCP servers of
// one source. Missing file → (nil, nil). No error ever carries a value read
// from the source.
func ReadGlobalServerNames(f GlobalFile) ([]string, error) {
	names, err := readGlobalNames(f)
	if err != nil {
		return nil, err
	}
	names = slices.DeleteFunc(names, func(n string) bool { return slices.Contains(f.Off, n) })
	slices.Sort(names)
	return slices.Compact(names), nil
}

func readGlobalNames(f GlobalFile) ([]string, error) {
	if f.Names != nil {
		b, err := readGlobalBytes(f)
		if err != nil || b == nil {
			return nil, err
		}
		names, err := f.Names(b)
		if err != nil {
			return nil, fmt.Errorf("cannot read the MCP servers of global MCP config %s: fix it or remove it", f.Path)
		}
		return names, nil
	}
	cur, err := ReadGlobalDoc(f)
	if err != nil || cur == nil {
		return nil, err
	}
	last := len(f.KeyPath) - 1
	for i, k := range f.KeyPath {
		next, ok := cur[k]
		if !ok || isJSONNull(next) {
			return nil, nil
		}
		if i == last && f.NameKey != "" {
			return listedNames(f, next)
		}
		var m map[string]json.RawMessage
		if json.Unmarshal(next, &m) != nil || m == nil {
			if i == last {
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
	return names, nil
}

// listedNames reads the active entries of a list of servers named by NameKey.
func listedNames(f GlobalFile, raw json.RawMessage) ([]string, error) {
	invalid := fmt.Errorf("global MCP config %s has an unreadable list %q: fix it or remove it",
		f.Path, strings.Join(f.KeyPath, "."))
	var entries []json.RawMessage
	if json.Unmarshal(raw, &entries) != nil {
		return nil, invalid
	}
	var names []string
	for _, entry := range entries {
		var fields map[string]json.RawMessage
		var name string
		if json.Unmarshal(entry, &fields) != nil || json.Unmarshal(fields[f.NameKey], &name) != nil || name == "" {
			return nil, invalid
		}
		if !switchedOff(f.Format, entry) {
			names = append(names, name)
		}
	}
	return names, nil
}

// readGlobalBytes returns the content of one source; a missing file → (nil, nil).
func readGlobalBytes(f GlobalFile) ([]byte, error) {
	b := f.Data
	if b == nil {
		var err error
		if b, err = os.ReadFile(f.Path); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil, nil
			}
			return nil, fmt.Errorf("cannot read global MCP config %s: fix its permissions or remove it", f.Path)
		}
	}
	if len(b) > f.maxBytes() {
		return nil, fmt.Errorf("global MCP config %s exceeds %d bytes", f.Path, f.maxBytes())
	}
	return b, nil
}

// ReadGlobalDoc reads the top-level keys of a JSON or TOML source as JSON; a
// missing file → (nil, nil).
func ReadGlobalDoc(f GlobalFile) (map[string]json.RawMessage, error) {
	b, err := readGlobalBytes(f)
	if err != nil || b == nil {
		return nil, err
	}
	syntax := "JSON"
	if f.Syntax == SyntaxTOML {
		syntax = "TOML"
		b, err = tomlToJSON(b)
	} else if f.Comments {
		b = stripComments(b)
	}
	var doc map[string]json.RawMessage
	if err != nil || json.Unmarshal(b, &doc) != nil || doc == nil {
		return nil, fmt.Errorf("global MCP config %s is not valid %s: fix it or remove it", f.Path, syntax)
	}
	return doc, nil
}

func tomlToJSON(b []byte) ([]byte, error) {
	// Free-form by nature, turned into JSON at once.
	var doc any
	if err := toml.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	return json.Marshal(doc)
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
