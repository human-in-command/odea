package mcpconf

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// CursorDoc is a typed `.cursor/mcp.json` document.
type CursorDoc struct {
	Mark       string                       `json:"odeaMcp"`
	LegacyMark string                       `json:"agoraMcp,omitempty"`
	Servers    map[string]CursorServerEntry `json:"mcpServers"`
}

// TranslateCursor builds the typed `.cursor/mcp.json` document (carrying
// CursorMark) and the turn environment variables (`ODEA_MCP_<SERVER>_<HEADER>`).
// Resolved headers and literal secret headers never appear in the returned
// document. Pure boundary adapter.
func TranslateCursor(servers []Server, resolved map[string]map[string]string, failures map[string]string) (CursorDoc, [][2]string, []string) {
	out := map[string]CursorServerEntry{}
	var env [][2]string
	var notes []string
	taken := map[string]bool{}
	for _, server := range servers {
		if cause, ok := failures[server.Name]; ok {
			notes = append(notes, fmt.Sprintf("%s ignored: headersHelper failed (%s)", server.Name, cause))
			continue
		}
		switch server.Kind {
		case "http", "sse":
			entry, note := cursorHTTPEntry(server, resolved, &env, taken)
			if note != "" {
				notes = append(notes, note)
				continue
			}
			out[server.Name] = entry
		case "stdio":
			if StdioHasSecret(server) {
				notes = append(notes, server.Name+" omitted: secret env")
				continue
			}
			out[server.Name] = cursorStdioEntry(server)
		}
	}
	return CursorDoc{Mark: CursorMark, Servers: out}, env, notes
}

// cursorHTTPEntry: the `.cursor/mcp.json` entry of an http or sse server; secret
// headers go to turn environment variables. A non-empty note means the server is
// ignored.
func cursorHTTPEntry(server Server, resolved map[string]map[string]string, env *[][2]string, taken map[string]bool) (CursorServerEntry, string) {
	headers := map[string]string{}
	if ents, ok := resolved[server.Name]; ok {
		placeHeaders(server.Name, ents, headers, env, taken)
	} else if server.Helper != "" {
		return CursorServerEntry{}, server.Name + " ignored: headersHelper failed (no headers)"
	} else {
		literals := map[string]string{}
		for key, val := range server.Headers {
			if SecretName(key) {
				placeHeaders(server.Name, map[string]string{key: val}, headers, env, taken)
			} else {
				literals[key] = val
			}
		}
		for key, val := range literals {
			headers[key] = val
		}
	}
	entry := CursorServerEntry{Type: server.Kind, URL: server.URL}
	if len(headers) > 0 {
		entry.Headers = headers
	}
	return entry, ""
}

// cursorStdioEntry: the `.cursor/mcp.json` entry of a stdio server.
func cursorStdioEntry(server Server) CursorServerEntry {
	entry := CursorServerEntry{Type: "stdio", Command: server.Command}
	if len(server.Args) > 0 {
		entry.Args = server.Args
	}
	if len(server.Env) > 0 {
		entry.Env = server.Env
	}
	if server.Cwd != "" {
		entry.Cwd = server.Cwd
	}
	return entry
}

func placeHeaders(server string, ents, dest map[string]string, env *[][2]string, taken map[string]bool) {
	keys := make([]string, 0, len(ents))
	for key := range ents {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		name := freeName(VariableName(server, key), taken)
		dest[key] = "${env:" + name + "}"
		*env = append(*env, [2]string{name, ents[key]})
	}
}

// VariableName returns the environment variable name carrying a secret header.
func VariableName(server, header string) string {
	return "ODEA_MCP_" + segment(server) + "_" + segment(header)
}

func segment(raw string) string {
	var buf strings.Builder
	gap := false
	for _, ch := range raw {
		if unicode.IsLetter(ch) || unicode.IsDigit(ch) {
			buf.WriteRune(unicode.ToUpper(ch))
			gap = false
			continue
		}
		if !gap && buf.Len() > 0 {
			buf.WriteByte('_')
			gap = true
		}
	}
	out := strings.Trim(buf.String(), "_")
	if out == "" {
		return "X"
	}
	return out
}

func freeName(base string, taken map[string]bool) string {
	name := base
	for idx := 2; taken[name]; idx++ {
		name = fmt.Sprintf("%s_%d", base, idx)
	}
	taken[name] = true
	return name
}

// StdioHasSecret reports whether a stdio server declares an env variable whose
// name looks like a credential/secret.
func StdioHasSecret(server Server) bool {
	for key := range server.Env {
		if SecretName(key) {
			return true
		}
	}
	return false
}

// SecretName reports whether an env variable or HTTP header name suggests a
// secret value that must never be written into a generated config file.
func SecretName(name string) bool {
	var buf strings.Builder
	for _, ch := range name {
		if unicode.IsLetter(ch) || unicode.IsDigit(ch) {
			buf.WriteRune(unicode.ToUpper(ch))
		} else if buf.Len() > 0 && !strings.HasSuffix(buf.String(), " ") {
			buf.WriteByte(' ')
		}
	}
	for _, word := range strings.Fields(buf.String()) {
		switch word {
		case "AUTHORIZATION", "CREDENTIAL", "CREDENTIALS", "KEY", "PASSPHRASE", "PASSWORD", "SECRET", "TOKEN":
			return true
		}
	}
	return false
}
