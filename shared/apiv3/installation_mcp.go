package apiv3

import "slices"

// ProjectMCPMode says what Odea does with a project's `.mcp.json` when it
// launches a tool.
type ProjectMCPMode string

// Project MCP modes.
const (
	// ProjectMCPNative: the tool reads `.mcp.json` itself from the project folder.
	ProjectMCPNative ProjectMCPMode = "native"
	// ProjectMCPInjected: Odea resolves `.mcp.json` and passes the servers to the tool.
	ProjectMCPInjected ProjectMCPMode = "injected"
	// ProjectMCPTranslated: Odea translates `.mcp.json` into the tool's own project file.
	ProjectMCPTranslated ProjectMCPMode = "translated"
	// ProjectMCPUnsupported: Odea does not pass `.mcp.json` to the tool.
	ProjectMCPUnsupported ProjectMCPMode = "unsupported"
)

// AllProjectMCPModes returns every project MCP mode.
func AllProjectMCPModes() []ProjectMCPMode {
	return []ProjectMCPMode{ProjectMCPNative, ProjectMCPInjected, ProjectMCPTranslated, ProjectMCPUnsupported}
}

// Valid reports whether m is one of the closed list.
func (m ProjectMCPMode) Valid() bool {
	return slices.Contains(AllProjectMCPModes(), m)
}

// GlobalMCPScope says what Odea knows of the user-level MCP configuration a
// tool merges into every session.
type GlobalMCPScope string

// Global MCP scopes.
const (
	// GlobalMCPIsolated: the tool is proven to ignore all global MCP configuration.
	GlobalMCPIsolated GlobalMCPScope = "isolated"
	// GlobalMCPAuditable: Odea reads the tool's global MCP files.
	GlobalMCPAuditable GlobalMCPScope = "auditable"
	// GlobalMCPUnauditable: the tool may merge global servers that Odea does not check.
	GlobalMCPUnauditable GlobalMCPScope = "unauditable"
)

// AllGlobalMCPScopes returns every global MCP scope.
func AllGlobalMCPScopes() []GlobalMCPScope {
	return []GlobalMCPScope{GlobalMCPIsolated, GlobalMCPAuditable, GlobalMCPUnauditable}
}

// Valid reports whether s is one of the closed list.
func (s GlobalMCPScope) Valid() bool {
	return slices.Contains(AllGlobalMCPScopes(), s)
}

// InstallationMCP is the MCP declaration of one tool installation, carried by
// PUT /api/v3/connector/installations and GET /api/v3/machines. It holds names
// only: never a URL, header, command, environment value or credential.
type InstallationMCP struct {
	ProjectMode        ProjectMCPMode `json:"project_mode"`
	GlobalScope        GlobalMCPScope `json:"global_scope"`
	DetectedGlobalMCPs []string       `json:"detected_global_mcps,omitempty"`
	// GlobalUnreadable: a global file of an auditable tool could not be read,
	// so the detected names are not the whole list.
	GlobalUnreadable bool `json:"global_unreadable,omitempty"`
}

// Normalized returns a copy of m holding only values of the closed lists, nil
// when m is nil or names an unknown mode or scope. Detected names are kept,
// sorted and deduplicated, only for an auditable scope.
func (m *InstallationMCP) Normalized() *InstallationMCP {
	if m == nil || !m.ProjectMode.Valid() || !m.GlobalScope.Valid() {
		return nil
	}
	out := &InstallationMCP{ProjectMode: m.ProjectMode, GlobalScope: m.GlobalScope}
	if m.GlobalScope == GlobalMCPAuditable {
		names := slices.Clone(m.DetectedGlobalMCPs)
		slices.Sort(names)
		out.DetectedGlobalMCPs = slices.Compact(names)
		out.GlobalUnreadable = m.GlobalUnreadable
	}
	return out
}
