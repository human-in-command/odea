package vibe

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/mcpconf"
	"odea/shared/apiv3"
)

// serversVariable: the variable Vibe reads its `mcp_servers` list from.
const serversVariable = "VIBE_MCP_SERVERS"

// MCPModes: contract.MCPDeclarer. Odea does not pass `.mcp.json` to Vibe.
// checkGlobalMCP reads the `[[mcp_servers]]` of its user and managed files and
// of VIBE_MCP_SERVERS; servers brought by plugins or by the organization are
// not there.
func (*Agent) MCPModes() (apiv3.ProjectMCPMode, apiv3.GlobalMCPScope) {
	return apiv3.ProjectMCPUnsupported, apiv3.GlobalMCPAuditable
}

func tomlFile(path string) contract.GlobalMCPFile {
	return contract.GlobalMCPFile{Path: path, KeyPath: []string{"mcp_servers"}, NameKey: "name",
		Syntax: mcpconf.SyntaxTOML, Format: mcpconf.FormatDisabledKey}
}

// globalMCPFiles: the sources a vibe turn started with env loads.
func (a *Agent) globalMCPFiles(env []string) []contract.GlobalMCPFile {
	home := machine.Expand(strings.TrimSpace(mcpconf.EnvValue(env, "VIBE_HOME")))
	if home == "" && a.home != "" {
		home = filepath.Join(a.home, ".vibe")
	}
	var files []contract.GlobalMCPFile
	if home != "" {
		fragments, _ := filepath.Glob(filepath.Join(home, "config.d", "*.toml"))
		for _, p := range append(fragments, filepath.Join(home, "config.toml")) {
			files = append(files, tomlFile(p))
		}
		files = append(files, contract.GlobalMCPFile{Path: filepath.Join(home, ".env"), Names: dotEnvServers})
	}
	switch a.goos {
	case "windows":
		if d := mcpconf.EnvValue(env, "ProgramData"); d != "" {
			files = append(files, tomlFile(filepath.Join(d, "MistralVibe", "managed_config.toml")))
		}
	case "darwin":
		files = append(files, tomlFile("/Library/Application Support/MistralVibe/managed_config.toml"))
	default:
		files = append(files, tomlFile("/etc/mistral-vibe/managed_config.toml"))
	}
	// Vibe reads its variables whatever their case.
	for _, kv := range slices.Backward(env) {
		if k, v, ok := strings.Cut(kv, "="); ok && strings.EqualFold(k, serversVariable) {
			files = append(files, contract.GlobalMCPFile{Path: serversVariable, Data: []byte(v), Names: listedServers})
			break
		}
	}
	return files
}

// listedServers reads the names of a JSON list of Vibe servers. Pure.
func listedServers(b []byte) ([]string, error) {
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, nil
	}
	var entries []struct {
		Name     string `json:"name"`
		Disabled bool   `json:"disabled"`
	}
	if err := json.Unmarshal(b, &entries); err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.Name == "" {
			return nil, os.ErrInvalid
		}
		if !e.Disabled {
			names = append(names, e.Name)
		}
	}
	return names, nil
}

// dotEnvServers reads the server list `$VIBE_HOME/.env` sets, if any. Pure.
func dotEnvServers(b []byte) ([]string, error) {
	var value string
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimPrefix(strings.TrimSpace(line), "export ")
		k, v, ok := strings.Cut(line, "=")
		if ok && strings.EqualFold(strings.TrimSpace(k), serversVariable) {
			value = strings.TrimSpace(v)
		}
	}
	if n := len(value); n >= 2 && (value[0] == '\'' || value[0] == '"') && value[n-1] == value[0] {
		value = value[1 : n-1]
	}
	return listedServers([]byte(value))
}

// GlobalMCPFiles: contract.MCPDeclarer, the sources checkGlobalMCP reads for a
// turn with the machine configuration's environment.
func (a *Agent) GlobalMCPFiles() []contract.GlobalMCPFile {
	return a.globalMCPFiles(a.turnEnv(a.confEnv(), "", nil))
}

// checkGlobalMCP audits the global servers of a turn about to start with env.
func (a *Agent) checkGlobalMCP(env []string) error {
	return a.Audit(a.conf.GlobalMCPs(), a.globalMCPFiles(env))
}

var (
	_ contract.MCPDeclarer     = (*Agent)(nil)
	_ contract.GlobalMCPPolicy = (*Agent)(nil)
)
