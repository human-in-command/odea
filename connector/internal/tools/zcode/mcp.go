package zcode

// ZCode 0.18.0 ignores `.mcp.json`: a project's MCP servers are missing from its sessions, and the first turn names them (GH #193).
// ZCode also merges global MCP configs (`~/.zcode/cli/config.json`, `~/.agents/mcp.json`): an active global server outside
// `allowed_global_mcps` refuses the launch, and a resume waits.

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"odea/connector/internal/mcpconf"
)

func (z *ZCode) WireAllowedGlobalMCPs(allowed []string) {
	z.mu.Lock()
	z.allowedGlobals = mcpconf.CloneAllowedGlobals(allowed)
	z.mu.Unlock()
}

func (z *ZCode) allowedGlobalMCPs() []string {
	z.mu.Lock()
	wired := mcpconf.CloneAllowedGlobals(z.allowedGlobals)
	z.mu.Unlock()
	return mcpconf.MergeAllowedGlobals(wired, mcpconf.ReadAllowedGlobals(z.conf.GlobalMCPs()))
}

func (z *ZCode) checkGlobalMCP() error {
	if z.home == "" {
		return nil
	}
	allowed := z.allowedGlobalMCPs()
	if allowed == nil {
		return nil
	}
	if err := mcpconf.CheckGlobalJSONFile(
		filepath.Join(z.home, ".zcode", "cli", "config.json"),
		allowed,
		"mcp", "servers",
	); err != nil {
		return err
	}
	return mcpconf.CheckGlobalJSONFile(
		filepath.Join(z.home, ".agents", "mcp.json"),
		allowed,
		"mcpServers",
	)
}

// It names the servers and nothing else of their configuration.
func projectMCPNotice(folder, repoRoot string) string {
	dirs := []string{folder}
	if repoRoot != "" && filepath.Clean(repoRoot) != filepath.Clean(folder) {
		dirs = append(dirs, repoRoot)
	}
	var names []string
	unreadable := false
	for _, dir := range dirs {
		pr, err := mcpconf.ReadProjectFile(dir)
		if err != nil {
			unreadable = true
			continue
		}
		for _, name := range pr.RawActive {
			// A name comes from the repository: one line, quoted and bounded.
			if r := []rune(name); len(r) > 60 {
				name = string(r[:60]) + "…"
			}
			if q := fmt.Sprintf("%q", name); !slices.Contains(names, q) {
				names = append(names, q)
			}
		}
	}
	const rest = 20
	if len(names) > rest {
		names = append(names[:rest:rest], fmt.Sprintf("and %d more", len(names)-rest))
	}
	switch {
	case len(names) > 0 && unreadable:
		return "You do not have the MCP servers of this project (" + strings.Join(names, ", ") + ", and those of a .mcp.json that cannot be read): ZCode does not load them."
	case len(names) > 0:
		return "You do not have the MCP servers of this project (" + strings.Join(names, ", ") + "): ZCode does not load them."
	case unreadable:
		return "You do not have the MCP servers this project may declare (its .mcp.json cannot be read): ZCode does not load them."
	}
	return ""
}
