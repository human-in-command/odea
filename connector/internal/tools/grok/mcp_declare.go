package grok

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/mcpconf"
	"odea/shared/apiv3"
)

// systemFolder holds Grok Build's machine-wide files on Unix.
const systemFolder = "/etc/grok"

// MCPModes: contract.MCPDeclarer. Odea does not pass `.mcp.json` to Grok.
// checkGlobalMCP reads the `[mcp_servers]` of its `config.toml` layers and the
// user files of Claude Code and Cursor it imports; servers brought by plugins,
// agent definitions or the account are not in those files.
func (*Agent) MCPModes() (apiv3.ProjectMCPMode, apiv3.GlobalMCPScope) {
	return apiv3.ProjectMCPUnsupported, apiv3.GlobalMCPAuditable
}

func tomlFile(path, table string) contract.GlobalMCPFile {
	return contract.GlobalMCPFile{Path: path, KeyPath: []string{table},
		Syntax: mcpconf.SyntaxTOML, Format: mcpconf.FormatEnabledKey}
}

// globalMCPFiles: the sources a grok turn started with env loads.
func (a *Agent) globalMCPFiles(env []string) []contract.GlobalMCPFile {
	value := func(name string) string { return strings.TrimSpace(mcpconf.EnvValue(env, name)) }
	home := machine.Expand(value("GROK_HOME"))
	if home == "" && a.Home != "" {
		home = filepath.Join(a.Home, ".grok")
	}
	var files []contract.GlobalMCPFile
	var user []string
	if a.Conf.Config != "" {
		user = append(user, machine.Expand(a.Conf.Config))
	}
	if home != "" {
		user = append(user, filepath.Join(home, "config.toml"), filepath.Join(home, "managed_config.toml"),
			filepath.Join(home, "requirements.toml"))
	}
	if a.Goos != "windows" {
		user = append(user, filepath.Join(systemFolder, "managed_config.toml"),
			filepath.Join(systemFolder, "requirements.toml"))
	}
	settings := userSettings(filepath.Join(home, "config.toml"))
	for _, p := range user {
		f := tomlFile(p, "mcp_servers")
		f.Off = settings.DisabledServers
		files = append(files, f)
	}
	if a.Home == "" {
		return files
	}
	if compatOn(value("GROK_CLAUDE_MCPS_ENABLED"), settings.Compat.Claude.MCPs) && !settings.ClaudeCompat.Imported {
		files = append(files, contract.GlobalMCPFile{Path: filepath.Join(a.Home, ".claude.json"),
			KeyPath: []string{"mcpServers"}, Format: mcpconf.FormatEveryEntry, MaxBytes: maxClaudeBytes,
			Off: settings.DisabledServers})
	}
	if compatOn(value("GROK_CURSOR_MCPS_ENABLED"), settings.Compat.Cursor.MCPs) {
		files = append(files, contract.GlobalMCPFile{Path: filepath.Join(a.Home, ".cursor", "mcp.json"),
			KeyPath: []string{"mcpServers"}, Format: mcpconf.FormatEveryEntry, Off: settings.DisabledServers})
	}
	return files
}

// maxClaudeBytes bounds Claude Code's global file, which also keeps the state
// of every project.
const maxClaudeBytes = 64 << 20

type compatSwitch struct {
	MCPs *bool `json:"mcps"`
}

// grokSettings: what Grok's user `config.toml` says about other sources.
type grokSettings struct {
	DisabledServers []string `json:"disabled_mcp_servers"`
	Compat          struct {
		Claude compatSwitch `json:"claude"`
		Cursor compatSwitch `json:"cursor"`
	} `json:"compat"`
	ClaudeCompat struct {
		Imported bool `json:"imported"`
	} `json:"claude_compat"`
}

// userSettings reads path; a file that cannot be read switches nothing off
// (its own audit refuses it).
func userSettings(path string) grokSettings {
	doc, err := mcpconf.ReadGlobalDoc(contract.GlobalMCPFile{Path: path, Syntax: mcpconf.SyntaxTOML})
	if err != nil || doc == nil {
		return grokSettings{}
	}
	raw, err := json.Marshal(doc)
	var s grokSettings
	if err != nil || json.Unmarshal(raw, &s) != nil {
		return grokSettings{}
	}
	return s
}

// compatOn: the environment wins over the file; imports are on by default.
func compatOn(env string, file *bool) bool {
	switch strings.ToLower(env) {
	case "0", "false", "no", "off":
		return false
	case "1", "true", "yes", "on":
		return true
	}
	return file == nil || *file
}

// GlobalMCPFiles: contract.MCPDeclarer, the sources checkGlobalMCP reads for a
// turn with the machine configuration's environment.
func (a *Agent) GlobalMCPFiles() []contract.GlobalMCPFile {
	return a.globalMCPFiles(a.turnEnv(a.confEnv(), ""))
}

// checkGlobalMCP audits the global servers of a turn about to start with env.
func (a *Agent) checkGlobalMCP(env []string) error {
	return a.Audit(a.Conf.GlobalMCPs(), a.globalMCPFiles(env))
}

var (
	_ contract.MCPDeclarer     = (*Agent)(nil)
	_ contract.GlobalMCPPolicy = (*Agent)(nil)
)
