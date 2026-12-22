package claude

import (
	"slices"
	"strings"

	"odea/connector/internal/contract"
)

var (
	_ contract.HoldsScopes       = (*Claude)(nil)
	_ contract.RunsSharedService = (*Claude)(nil)
)

// HeldScopes: contract.HoldsScopes — Claude Code records no scope name: its
// sessions are matched by their processes, those of its registry and the turns
// of the conversations spawned here.
func (c *Claude) HeldScopes() (names []string, pids []int) {
	for _, e := range c.Registry() {
		if pid, ok := pidOf(e.PID); ok {
			pids = append(pids, pid)
		}
	}
	c.lmu.Lock()
	defer c.lmu.Unlock()
	for _, r := range c.launchedList {
		if !r.Terminated {
			pids = append(pids, r.PID)
		}
	}
	return nil, pids
}

// IsSharedService: contract.RunsSharedService — the background service that
// holds the `claude --bg` sessions (`claude daemon run`).
func (*Claude) IsSharedService(argv []string) bool {
	i := slices.Index(argv, "daemon")
	if i < 1 || i+1 >= len(argv) || argv[i+1] != "run" {
		return false
	}
	// The native binary is named after its version, under a `claude` folder;
	// the npm one is run by node.
	return strings.Contains(strings.ToLower(strings.Join(argv[:i], " ")), "claude")
}
