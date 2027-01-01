package connector

import (
	"slices"

	"odea/connector/internal/contract"
	"odea/connector/internal/mcpconf"
	"odea/shared/apiv3"
)

// Only names of the global MCP servers leave the machine, never a URL, header, command,
// environment value or credential. Read only for an auditable tool; nil for a tool without MCP modes.
func installationMCP(t contract.Tool) *apiv3.InstallationMCP {
	d, ok := t.(contract.MCPDeclarer)
	if !ok {
		return nil
	}
	mode, scope := d.MCPModes()
	out := &apiv3.InstallationMCP{ProjectMode: mode, GlobalScope: scope}
	if scope != apiv3.GlobalMCPAuditable {
		return out
	}
	var names []string
	for _, f := range d.GlobalMCPFiles() {
		// The launch-time audit is the place that refuses: the declaration
		// reports the names it can read and says when it could not read all.
		got, err := mcpconf.ReadGlobalServerNames(f)
		if err != nil {
			out.GlobalUnreadable = true
			continue
		}
		names = append(names, got...)
	}
	slices.Sort(names)
	out.DetectedGlobalMCPs = slices.Compact(names)
	return out
}
