package gemini

// Per-session MCP configuration for Gemini (`agy acp`), backed by the shared
// `mcpconf` package:
//   - Checks `~/.gemini/config/mcp_config.json` against `allowed_global_mcps`
//     (refusing launch/resume if an unauthorized global server would leak in,
//     since `agy acp` always loads its global `mcp_config.json`).
//   - Reads `<folder>/.mcp.json`, executes any `headersHelper` locally (5 s,
//     bounded stdout, never logged or written to disk), and translates servers
//     into the ACP `mcpServers` payload passed in `session/new` and
//     `session/resume`.
//   - Refuses deterministically when a `headersHelper` fails, a server uses an
//     unsupported transport (`sse`), or a `stdio` server carries secret env.

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"odea/connector/internal/mcpconf"
)

func (a *Agent) WireAllowedGlobalMCPs(allowed []string) {
	a.mu.Lock()
	a.allowedGlobals = mcpconf.CloneAllowedGlobals(allowed)
	a.mu.Unlock()
}

func (a *Agent) WireCommandGate(gate mcpconf.CommandGate) {
	a.mu.Lock()
	a.gate = gate
	a.mu.Unlock()
}

func (a *Agent) commandGate() mcpconf.CommandGate {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.gate
}

func (a *Agent) allowedGlobalMCPs() []string {
	a.mu.Lock()
	wired := mcpconf.CloneAllowedGlobals(a.allowedGlobals)
	a.mu.Unlock()
	return mcpconf.MergeAllowedGlobals(wired, mcpconf.ReadAllowedGlobals(a.conf.GlobalMCPs()))
}

// checkGlobalMCP verifies `~/.gemini/config/mcp_config.json` against the
// connector's opt-in `allowed_global_mcps` allowlist. When `allowed_global_mcps`
// is absent (nil) or configFolder is unset, auditing is disabled.
func (a *Agent) checkGlobalMCP() error {
	if a.configFolder == "" {
		return nil
	}
	allowed := a.allowedGlobalMCPs()
	if allowed == nil {
		return nil
	}
	return mcpconf.CheckGlobalJSONFile(
		filepath.Join(a.configFolder, "mcp_config.json"),
		allowed,
		"mcpServers",
	)
}

func marshalACPServers(servers []mcpconf.ACPEntry) ([]json.RawMessage, error) {
	out := make([]json.RawMessage, 0, len(servers))
	for _, s := range servers {
		b, err := json.Marshal(s)
		if err != nil {
			return nil, err
		}
		out = append(out, json.RawMessage(b))
	}
	return out, nil
}

// prepareACPMCP reads `<folder>/.mcp.json`, runs local headersHelpers, and
// builds the ACP `mcpServers` slice for `session/new` and `session/resume`.
// Never returns nil on success (always a non-nil slice so JSON encodes `[]`).
func (a *Agent) prepareACPMCP(folder string) ([]json.RawMessage, error) {
	pr, err := mcpconf.ReadProjectFile(folder)
	if err != nil {
		return nil, err
	}
	if !pr.Present {
		return []json.RawMessage{}, nil
	}
	if len(pr.Notes) > 0 {
		return nil, errors.New(strings.Join(pr.Notes, "; "))
	}
	if len(pr.Servers) == 0 {
		return []json.RawMessage{}, nil
	}
	approved, err := mcpconf.Approve(folder, pr.Servers, a.commandGate())
	if err != nil {
		return nil, err
	}
	resolved, failures := mcpconf.ResolveHelpers(folder, approved, a.mcpHelper)
	acpServers, err := mcpconf.ToACP(approved, resolved, failures)
	if err != nil {
		return nil, err
	}
	out, err := marshalACPServers(acpServers)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(pr.Servers))
	for i, s := range pr.Servers {
		names[i] = s.Name
	}
	a.journal("mcp %s: %s", folder, strings.Join(names, ", "))
	return out, nil
}
