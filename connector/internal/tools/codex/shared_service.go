package codex

import (
	"slices"

	"odea/connector/internal/contract"
)

var _ contract.RunsSharedService = (*Codex)(nil)

// IsSharedService: contract.RunsSharedService — the daemon that carries all
// the user's Codex sessions (`codex app-server …`).
func (*Codex) IsSharedService(argv []string) bool {
	return IsCodex(argv) && slices.Contains(argv[1:], "app-server")
}
