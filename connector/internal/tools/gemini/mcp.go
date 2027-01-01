package gemini

// `agy acp` always loads the global `mcp_config.json`, so launch and resume refuse an unauthorized global server.
// `headersHelper` runs locally (5 s, output never logged or written to disk). Refused: a failing helper, `sse`, a `stdio` server with secret env.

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

// Opt-in: auditing is disabled when `allowed_global_mcps` is absent (nil) or the config folder is unset.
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

// Never nil on success, so JSON encodes `[]`.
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
