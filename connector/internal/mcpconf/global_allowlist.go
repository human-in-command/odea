package mcpconf

import "sync"

// GlobalAllowlist holds the machine allowlist the connector wires into a tool.
// Embedded in an adapter, it implements contract.GlobalMCPPolicy.
type GlobalAllowlist struct {
	mu    sync.Mutex
	wired []string
}

func (g *GlobalAllowlist) WireAllowedGlobalMCPs(allowed []string) {
	g.mu.Lock()
	g.wired = CloneAllowedGlobals(allowed)
	g.mu.Unlock()
}

func (g *GlobalAllowlist) Audit(local *[]string, files []GlobalFile) error {
	g.mu.Lock()
	wired := CloneAllowedGlobals(g.wired)
	g.mu.Unlock()
	return CheckGlobalFiles(files, MergeAllowedGlobals(wired, ReadAllowedGlobals(local)))
}
