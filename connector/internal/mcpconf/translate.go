package mcpconf

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// ACPHeader is a single header/env pair in the ACP 1.0 payload.
type ACPHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ACPEntry is a typed ACP 1.0 `mcpServers` entry.
type ACPEntry struct {
	Type    string      `json:"type,omitempty"`
	Name    string      `json:"name"`
	URL     string      `json:"url,omitempty"`
	Headers []ACPHeader `json:"headers,omitempty"`
	Command string      `json:"command,omitempty"`
	Args    []string    `json:"args,omitempty"`
	Env     []ACPHeader `json:"env,omitempty"`
}

// toACPTyped converts parsed project servers and resolved helper headers into
// typed ACP 1.0 entries. Pure.
func toACPTyped(servers []Server, resolved map[string]map[string]string, failures map[string]string) ([]ACPEntry, error) {
	if len(failures) > 0 {
		return nil, errors.New(FormatHelperFailures(failures))
	}
	out := make([]ACPEntry, 0, len(servers))
	for _, s := range servers {
		switch s.Kind {
		case "http":
			var hdrs map[string]string
			if s.Helper != "" {
				var ok bool
				hdrs, ok = resolved[s.Name]
				if !ok || len(hdrs) == 0 {
					return nil, fmt.Errorf("headersHelper failed for MCP server %q (no headers)", s.Name)
				}
			} else {
				if err := SafeHeaders(s.Headers); err != nil {
					return nil, fmt.Errorf("MCP server %q has invalid headers (%w)", s.Name, err)
				}
				hdrs = s.Headers
			}
			out = append(out, ACPEntry{
				Type:    "http",
				Name:    s.Name,
				URL:     s.URL,
				Headers: toNamedPairs(hdrs),
			})
		case "sse":
			return nil, fmt.Errorf("MCP server %q uses type %q, which is not supported by ACP (supported: http, stdio)", s.Name, s.Kind)
		case "stdio":
			if StdioHasSecret(s) {
				return nil, fmt.Errorf("MCP server %q defines a secret-looking env variable in .mcp.json: keep secrets in local user config, never in the repository", s.Name)
			}
			args := s.Args
			if args == nil {
				args = []string{}
			}
			out = append(out, ACPEntry{
				Name:    s.Name,
				Command: s.Command,
				Args:    args,
				Env:     toNamedPairs(s.Env),
			})
		default:
			return nil, fmt.Errorf("MCP server %q uses unsupported type %q", s.Name, s.Kind)
		}
	}
	return out, nil
}

// ToACP converts parsed project servers and resolved helper headers into the
// ACP 1.0 `mcpServers` slice accepted by `agy acp` `session/new` and
// `session/resume`. Returns a deterministic error if any server failed its
// headersHelper, uses an unsupported transport (`sse`), or carries a hardcoded
// secret in a stdio `env` block. Pure boundary adapter.
func ToACP(servers []Server, resolved map[string]map[string]string, failures map[string]string) ([]map[string]any, error) {
	entries, err := toACPTyped(servers, resolved, failures)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(entries))
	for i, e := range entries {
		if e.Type == "http" {
			out[i] = map[string]any{
				"type":    e.Type,
				"name":    e.Name,
				"url":     e.URL,
				"headers": pairsToMaps(e.Headers),
			}
			continue
		}
		out[i] = map[string]any{
			"name":    e.Name,
			"command": e.Command,
			"args":    e.Args,
			"env":     pairsToMaps(e.Env),
		}
	}
	return out, nil
}

func pairsToMaps(pairs []ACPHeader) []map[string]string {
	out := make([]map[string]string, len(pairs))
	for i, p := range pairs {
		out[i] = map[string]string{"name": p.Name, "value": p.Value}
	}
	return out
}

func toNamedPairs(m map[string]string) []ACPHeader {
	if len(m) == 0 {
		return []ACPHeader{}
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]ACPHeader, len(keys))
	for i, k := range keys {
		out[i] = ACPHeader{Name: k, Value: m[k]}
	}
	return out
}

// CursorServerEntry is a typed `.cursor/mcp.json` server entry.
type CursorServerEntry struct {
	Type    string            `json:"type"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Cwd     string            `json:"cwd,omitempty"`
}

// CursorDoc is a typed `.cursor/mcp.json` document.
type CursorDoc struct {
	Mark    string
	Servers map[string]CursorServerEntry
}

func translateCursorTyped(servers []Server, resolved map[string]map[string]string, failures map[string]string) (CursorDoc, [][2]string, []string) {
	out := map[string]CursorServerEntry{}
	var env [][2]string
	var notes []string
	taken := map[string]bool{}
	for _, s := range servers {
		if cause, ok := failures[s.Name]; ok {
			notes = append(notes, fmt.Sprintf("%s ignored: headersHelper failed (%s)", s.Name, cause))
			continue
		}
		switch s.Kind {
		case "http", "sse":
			entry, note := cursorHTTPEntry(s, resolved, &env, taken)
			if note != "" {
				notes = append(notes, note)
				continue
			}
			out[s.Name] = entry
		case "stdio":
			if StdioHasSecret(s) {
				notes = append(notes, s.Name+" omitted: secret env")
				continue
			}
			out[s.Name] = cursorStdioEntry(s)
		}
	}
	return CursorDoc{Mark: CursorMark, Servers: out}, env, notes
}

// TranslateCursor builds the `.cursor/mcp.json` document (carrying CursorMark)
// and the turn environment variables (`ODEA_MCP_<SERVER>_<HEADER>`). Resolved
// headers and literal secret headers never appear in the returned document.
// Pure boundary adapter.
func TranslateCursor(servers []Server, resolved map[string]map[string]string, failures map[string]string) (map[string]any, [][2]string, []string) {
	doc, env, notes := translateCursorTyped(servers, resolved, failures)
	out := make(map[string]any, len(doc.Servers))
	for name, s := range doc.Servers {
		m := map[string]any{"type": s.Type}
		if s.Type == "stdio" {
			m["command"] = s.Command
			if len(s.Args) > 0 {
				m["args"] = s.Args
			}
			if len(s.Env) > 0 {
				m["env"] = s.Env
			}
			if s.Cwd != "" {
				m["cwd"] = s.Cwd
			}
		} else {
			m["url"] = s.URL
			if len(s.Headers) > 0 {
				m["headers"] = s.Headers
			}
		}
		out[name] = m
	}
	return map[string]any{CursorMarkKey: doc.Mark, "mcpServers": out}, env, notes
}

// cursorHTTPEntry: the `.cursor/mcp.json` entry of an http or sse server; secret
// headers go to turn environment variables. A non-empty note means the server is
// ignored.
func cursorHTTPEntry(s Server, resolved map[string]map[string]string, env *[][2]string, taken map[string]bool) (CursorServerEntry, string) {
	h := map[string]string{}
	if ents, ok := resolved[s.Name]; ok {
		placeHeaders(s.Name, ents, h, env, taken)
	} else if s.Helper != "" {
		return CursorServerEntry{}, s.Name + " ignored: headersHelper failed (no headers)"
	} else {
		literals := map[string]string{}
		for k, v := range s.Headers {
			if SecretName(k) {
				placeHeaders(s.Name, map[string]string{k: v}, h, env, taken)
			} else {
				literals[k] = v
			}
		}
		for k, v := range literals {
			h[k] = v
		}
	}
	entry := CursorServerEntry{Type: s.Kind, URL: s.URL}
	if len(h) > 0 {
		entry.Headers = h
	}
	return entry, ""
}

// cursorStdioEntry: the `.cursor/mcp.json` entry of a stdio server.
func cursorStdioEntry(s Server) CursorServerEntry {
	entry := CursorServerEntry{Type: "stdio", Command: s.Command}
	if len(s.Args) > 0 {
		entry.Args = s.Args
	}
	if len(s.Env) > 0 {
		entry.Env = s.Env
	}
	if s.Cwd != "" {
		entry.Cwd = s.Cwd
	}
	return entry
}

func placeHeaders(server string, ents, dest map[string]string, env *[][2]string, taken map[string]bool) {
	keys := make([]string, 0, len(ents))
	for k := range ents {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		name := freeName(VariableName(server, k), taken)
		dest[k] = "${env:" + name + "}"
		*env = append(*env, [2]string{name, ents[k]})
	}
}

// VariableName returns the environment variable name carrying a secret header.
func VariableName(server, header string) string {
	return "ODEA_MCP_" + segment(server) + "_" + segment(header)
}

func segment(s string) string {
	var b strings.Builder
	gap := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToUpper(r))
			gap = false
			continue
		}
		if !gap && b.Len() > 0 {
			b.WriteByte('_')
			gap = true
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "X"
	}
	return out
}

func freeName(base string, taken map[string]bool) string {
	n := base
	for i := 2; taken[n]; i++ {
		n = fmt.Sprintf("%s_%d", base, i)
	}
	taken[n] = true
	return n
}

// StdioHasSecret reports whether a stdio server declares an env variable whose
// name looks like a credential/secret.
func StdioHasSecret(s Server) bool {
	for k := range s.Env {
		if SecretName(k) {
			return true
		}
	}
	return false
}

// SecretName reports whether an env variable or HTTP header name suggests a
// secret value that must never be written into a generated config file.
func SecretName(name string) bool {
	var b strings.Builder
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToUpper(r))
		} else if b.Len() > 0 && !strings.HasSuffix(b.String(), " ") {
			b.WriteByte(' ')
		}
	}
	for _, word := range strings.Fields(b.String()) {
		switch word {
		case "AUTHORIZATION", "CREDENTIAL", "CREDENTIALS", "KEY", "PASSPHRASE", "PASSWORD", "SECRET", "TOKEN":
			return true
		}
	}
	return false
}
