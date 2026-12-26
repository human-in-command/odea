package mcpconf

import (
	"errors"
	"fmt"
	"slices"
)

// ACPEntry is a typed ACP 1.0 `mcpServers` entry.
type ACPEntry struct {
	Type    string      `json:"type,omitempty"`
	Name    string      `json:"name"`
	URL     string      `json:"url,omitempty"`
	Headers []ACPHeader `json:"headers,omitzero"`
	Command string      `json:"command,omitempty"`
	Args    []string    `json:"args,omitzero"`
	Env     []ACPHeader `json:"env,omitzero"`
}

// ToACP converts parsed project servers and resolved helper headers into the
// typed ACP 1.0 `mcpServers` slice accepted by `agy acp` `session/new` and
// `session/resume`. Returns a deterministic error if any server failed its
// headersHelper, uses an unsupported transport (`sse`), or carries a hardcoded
// secret in a stdio `env` block. Pure boundary adapter.
func ToACP(servers []Server, resolved map[string]map[string]string, failures map[string]string) ([]ACPEntry, error) {
	if len(failures) > 0 {
		return nil, errors.New(FormatHelperFailures(failures))
	}
	out := make([]ACPEntry, 0, len(servers))
	for _, server := range servers {
		switch server.Kind {
		case "http":
			var hdrs map[string]string
			if server.Helper != "" {
				var ok bool
				hdrs, ok = resolved[server.Name]
				if !ok || len(hdrs) == 0 {
					return nil, fmt.Errorf("headersHelper failed for MCP server %q (no headers)", server.Name)
				}
			} else {
				if err := SafeHeaders(server.Headers); err != nil {
					return nil, fmt.Errorf("MCP server %q has invalid headers (%w)", server.Name, err)
				}
				hdrs = server.Headers
			}
			out = append(out, ACPEntry{
				Type:    "http",
				Name:    server.Name,
				URL:     server.URL,
				Headers: toNamedPairs(hdrs),
			})
		case "sse":
			return nil, fmt.Errorf("MCP server %q uses type %q, which is not supported by ACP (supported: http, stdio)", server.Name, server.Kind)
		case "stdio":
			if StdioHasSecret(server) {
				return nil, fmt.Errorf("MCP server %q defines a secret-looking env variable in .mcp.json: keep secrets in local user config, never in the repository", server.Name)
			}
			args := server.Args
			if args == nil {
				args = []string{}
			}
			out = append(out, ACPEntry{
				Name:    server.Name,
				Command: server.Command,
				Args:    args,
				Env:     toNamedPairs(server.Env),
			})
		default:
			return nil, fmt.Errorf("MCP server %q uses unsupported type %q", server.Name, server.Kind)
		}
	}
	return out, nil
}

func toNamedPairs(pairs map[string]string) []ACPHeader {
	if len(pairs) == 0 {
		return []ACPHeader{}
	}
	keys := make([]string, 0, len(pairs))
	for key := range pairs {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	out := make([]ACPHeader, len(keys))
	for idx, key := range keys {
		out[idx] = ACPHeader{Name: key, Value: pairs[key]}
	}
	return out
}
