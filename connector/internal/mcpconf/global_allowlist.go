package mcpconf

import "sync"

// GlobalAllowlist holds the machine allowlist the connector wires into a tool.
// Embedded in an adapter, it implements contract.GlobalMCPPolicy.
type GlobalAllowlist struct {
	mu    sync.Mutex
	wired []string
}

// WireAllowedGlobalMCPs: contract.GlobalMCPPolicy.
func (g *GlobalAllowlist) WireAllowedGlobalMCPs(allowed []string) {
	g.mu.Lock()
	g.wired = CloneAllowedGlobals(allowed)
	g.mu.Unlock()
}

// Audit checks files against the union of the wired list and the tool's own
// `allowed_global_mcps` (local, nil when the key is absent).
func (g *GlobalAllowlist) Audit(local *[]string, files []GlobalFile) error {
	g.mu.Lock()
	wired := CloneAllowedGlobals(g.wired)
	g.mu.Unlock()
	return CheckGlobalFiles(files, MergeAllowedGlobals(wired, ReadAllowedGlobals(local)))
}
