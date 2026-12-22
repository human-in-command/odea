package pi

import (
	"path/filepath"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/mcpconf"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

// MCPModes: contract.MCPDeclarer. Odea does not pass `.mcp.json` to Pi. Pi
// loads the servers of its user-level `mcp.json` (its documented behavior),
// which checkGlobalMCP reads; the turns run with --no-approve, so the project's
// `.pi/mcp.json` is not loaded.
func (*Agent) MCPModes() (apiv3.ProjectMCPMode, apiv3.GlobalMCPScope) {
	return apiv3.ProjectMCPUnsupported, apiv3.GlobalMCPAuditable
}

// globalMCPFiles: the file a pi turn started with env reads.
func (a *Agent) globalMCPFiles(env []string) []contract.GlobalMCPFile {
	dir := strings.TrimSpace(mcpconf.EnvValue(env, "PI_CODING_AGENT_DIR"))
	if dir == "" {
		dir = filepath.Join(a.Home, ".pi", "agent")
	}
	return []contract.GlobalMCPFile{{
		Path:     filepath.Join(machine.Expand(dir), "mcp.json"),
		KeyPath:  []string{"mcpServers"},
		Format:   mcpconf.FormatEnabledKey,
		Comments: true,
	}}
}

// GlobalMCPFiles: contract.MCPDeclarer, the file checkGlobalMCP reads for a
// turn with the machine configuration's environment.
func (a *Agent) GlobalMCPFiles() []contract.GlobalMCPFile {
	return a.globalMCPFiles(turnspine.TurnEnv(&a.Core, turnspine.ConfEnv(&a.Core), ""))
}

// checkGlobalMCP audits the global servers of a turn about to start with env.
func (a *Agent) checkGlobalMCP(env []string) error {
	return a.Audit(a.Conf.GlobalMCPs(), a.globalMCPFiles(env))
}

var (
	_ contract.MCPDeclarer     = (*Agent)(nil)
	_ contract.GlobalMCPPolicy = (*Agent)(nil)
)
