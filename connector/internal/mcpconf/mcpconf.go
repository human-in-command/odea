// Package mcpconf parses project `.mcp.json` files (Claude Code format), runs
// local `headersHelper` commands safely without leaking secrets to logs or disk,
// audits tool-global MCP configs against the connector's `allowed_global_mcps`
// allowlist, and translates resolved servers into tool-specific representations
// (ACP `mcpServers` for Gemini `agy acp`, `.cursor/mcp.json` for cursor-agent).
package mcpconf

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"odea/shared/apiv3"
)

const (
	HelperTimeout   = 5 * time.Second
	MaxHelperOutput = 64 << 10
	MaxFileSize     = 1 << 20
	CursorMarkKey   = "odeaMcp"
	CursorMark      = "v1"
)

type Server struct {
	Name    string
	Kind    string // "http", "sse", "stdio"
	URL     string
	Headers map[string]string
	Helper  string
	Command string
	Args    []string
	Env     map[string]string
	Cwd     string
}

// Opt-in semantics:
//   - Key absent (nil pointer) -> returns nil (global MCP auditing disabled).
//   - Key present, including empty `[]` -> returns a non-nil slice (global MCP
//     auditing enabled; empty `[]` refuses every active global MCP server).
func ReadAllowedGlobals(allowed *[]string) []string {
	if allowed == nil {
		return nil
	}
	return MergeAllowedGlobals(*allowed, []string{})
}

// MaxDeclaredGlobalName bounds a global MCP server name Odea accepts; the rule
// itself lives in apiv3.ValidateGlobalMCPName.
const MaxDeclaredGlobalName = apiv3.MaxGlobalMCPNameLen

// CloneAllowedGlobals copies an allowlist while preserving nil (opt-in
// disabled) versus non-nil empty `[]string{}` (opt-in enabled, allow none).
func CloneAllowedGlobals(allowed []string) []string {
	if allowed == nil {
		return nil
	}
	out := make([]string, len(allowed))
	copy(out, allowed)
	return out
}

// When both inputs are nil, returns nil (audit disabled). When either input is
// non-nil (including an empty slice), returns a non-nil slice (audit enabled).
func MergeAllowedGlobals(first, second []string) []string {
	if first == nil && second == nil {
		return nil
	}
	seen := map[string]bool{}
	out := []string{}
	for _, list := range [][]string{first, second} {
		for _, item := range list {
			name := strings.TrimSpace(item)
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

type rawServerJSON struct {
	Disabled      json.RawMessage `json:"disabled"`
	Type          json.RawMessage `json:"type"`
	URL           json.RawMessage `json:"url"`
	ServerURL     json.RawMessage `json:"serverUrl"`
	Command       json.RawMessage `json:"command"`
	HeadersHelper json.RawMessage `json:"headersHelper"`
	Headers       json.RawMessage `json:"headers"`
	Cwd           json.RawMessage `json:"cwd"`
	Args          json.RawMessage `json:"args"`
	Env           json.RawMessage `json:"env"`
}

func jsonString(raw json.RawMessage) (string, bool) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return "", false
	}
	var str string
	if json.Unmarshal(raw, &str) != nil {
		return "", false
	}
	return str, true
}

func jsonBoolTrue(raw json.RawMessage) bool {
	if len(bytes.TrimSpace(raw)) == 0 {
		return false
	}
	var flag bool
	return json.Unmarshal(raw, &flag) == nil && flag
}

func isEntryDisabled(raw json.RawMessage) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return false
	}
	return jsonBoolTrue(fields["disabled"])
}

func Parse(raw []byte) ([]Server, []string) {
	if len(raw) == 0 {
		return nil, nil
	}
	var parsed projectFileJSON
	if json.Unmarshal(raw, &parsed) != nil || !parsed.present {
		return nil, nil
	}
	return parseProjectDoc(parsed)
}

func parseProjectDoc(doc projectFileJSON) ([]Server, []string) {
	if len(doc.MCPServers) == 0 {
		return nil, nil
	}
	names := make([]string, 0, len(doc.MCPServers))
	for name := range doc.MCPServers {
		names = append(names, name)
	}
	slices.Sort(names)
	var out []Server
	var notes []string
	for _, name := range names {
		if isEntryDisabled(doc.MCPServers[name]) {
			continue
		}
		server, note := parseOneServer(name, doc.MCPServers[name])
		if note != "" {
			notes = append(notes, note)
		}
		if server.Name != "" {
			out = append(out, server)
		}
	}
	return out, notes
}

func parseOneServer(name string, raw json.RawMessage) (Server, string) {
	var spec rawServerJSON
	if json.Unmarshal(raw, &spec) != nil || isJSONNull(raw) {
		return Server{}, name + " ignored: malformed definition"
	}
	var objCheck map[string]json.RawMessage
	if json.Unmarshal(raw, &objCheck) != nil || objCheck == nil {
		return Server{}, name + " ignored: malformed definition"
	}
	kind, _ := jsonString(spec.Type)
	if kind == "remote" {
		kind = "http"
	}
	url, _ := jsonString(spec.URL)
	if url == "" {
		url, _ = jsonString(spec.ServerURL)
	}
	command, _ := jsonString(spec.Command)
	if kind == "" {
		switch {
		case url != "":
			kind = "http"
		case command != "":
			kind = "stdio"
		default:
			return Server{}, name + " ignored: missing type"
		}
	}
	switch kind {
	case "http", "sse":
		return parseHTTPServer(name, kind, url, spec)
	case "stdio":
		if url != "" {
			// A url takes precedence: treat as http rather than stdio.
			return parseHTTPServer(name, "http", url, spec)
		}
		return parseStdioServer(name, command, spec)
	default:
		if url != "" {
			return parseHTTPServer(name, "http", url, spec)
		}
		return Server{}, fmt.Sprintf("%s ignored: type %q has no equivalent", name, kind)
	}
}

func parseHTTPServer(name, kind, url string, spec rawServerJSON) (Server, string) {
	if url == "" {
		return Server{}, name + " ignored: " + kind + " server missing url"
	}
	server := Server{Name: name, Kind: kind, URL: url}
	if helper, ok := jsonString(spec.HeadersHelper); ok && strings.TrimSpace(helper) != "" {
		server.Helper = helper
		return server, ""
	}
	if !isJSONNull(spec.Headers) {
		var raw map[string]json.RawMessage
		if json.Unmarshal(spec.Headers, &raw) == nil && raw != nil {
			headers, note := literalHeaders(name, raw)
			if note != "" {
				return Server{}, note
			}
			server.Headers = headers
		}
	}
	return server, ""
}

func parseStdioServer(name, command string, spec rawServerJSON) (Server, string) {
	if command == "" {
		return Server{}, name + " ignored: stdio server missing command"
	}
	server := Server{Name: name, Kind: "stdio", Command: command}
	if cwd, ok := jsonString(spec.Cwd); ok {
		server.Cwd = cwd
	}
	args, note := parseStdioArgs(name, spec.Args)
	if note != "" {
		return Server{}, note
	}
	server.Args = args
	env, note := parseStdioEnv(name, spec.Env)
	if note != "" {
		return Server{}, note
	}
	server.Env = env
	return server, ""
}

func parseStdioArgs(name string, raw json.RawMessage) ([]string, string) {
	if isJSONNull(raw) {
		return nil, ""
	}
	var rawArgs []json.RawMessage
	if json.Unmarshal(raw, &rawArgs) != nil || rawArgs == nil {
		return nil, ""
	}
	var args []string
	for _, entry := range rawArgs {
		val, ok := jsonString(entry)
		if !ok {
			return nil, name + " ignored: non-string args"
		}
		args = append(args, val)
	}
	return args, ""
}

func parseStdioEnv(name string, raw json.RawMessage) (map[string]string, string) {
	if isJSONNull(raw) {
		return nil, ""
	}
	var rawEnv map[string]json.RawMessage
	if json.Unmarshal(raw, &rawEnv) != nil || rawEnv == nil {
		return nil, ""
	}
	env := make(map[string]string, len(rawEnv))
	keys := make([]string, 0, len(rawEnv))
	for key := range rawEnv {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		val, ok := jsonString(rawEnv[key])
		if !ok {
			return nil, name + " ignored: non-string env"
		}
		env[key] = val
	}
	return env, ""
}

func literalHeaders(name string, raw map[string]json.RawMessage) (map[string]string, string) {
	out := map[string]string{}
	for key, val := range raw {
		str, ok := jsonString(val)
		if !ok {
			return nil, name + " ignored: non-string header"
		}
		out[key] = str
	}
	return out, ""
}

func SafeHeaders(headers map[string]string) error {
	for key, val := range headers {
		if key == "" || strings.ContainsAny(key, "\r\n\x00") || strings.ContainsAny(val, "\r\n\x00") {
			return errors.New("unreadable header")
		}
	}
	return nil
}

func ResolveHelpers(folder string, approved ApprovedServers, helper HelperFunc) (map[string]map[string]string, map[string]string) {
	if helper == nil {
		helper = RunHelper
	}
	resolved := map[string]map[string]string{}
	failures := map[string]string{}
	for _, server := range approved.servers {
		if server.Helper == "" {
			continue
		}
		headers, err := helper(folder, server.Helper)
		if err != nil {
			failures[server.Name] = err.Error()
			continue
		}
		if err := SafeHeaders(headers); err != nil {
			failures[server.Name] = err.Error()
			continue
		}
		if len(headers) == 0 {
			failures[server.Name] = "no headers"
			continue
		}
		resolved[server.Name] = headers
	}
	return resolved, failures
}

// The output never exposes secret values: only the server name and the cause are kept.
func FormatHelperFailures(failures map[string]string) string {
	if len(failures) == 0 {
		return ""
	}
	names := make([]string, 0, len(failures))
	for name := range failures {
		names = append(names, name)
	}
	slices.Sort(names)
	parts := make([]string, len(names))
	for idx, name := range names {
		parts[idx] = fmt.Sprintf("%s (%s)", name, failures[name])
	}
	return "headersHelper failed for MCP server(s): " + strings.Join(parts, "; ")
}
