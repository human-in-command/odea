package codex

import (
	"slices"

	"odea/connector/internal/contract"
)

var _ contract.RunsSharedService = (*Codex)(nil)

// The daemon that carries all the user's Codex sessions is `codex app-server …`.
func (*Codex) IsSharedService(argv []string) bool {
	return IsCodex(argv) && slices.Contains(argv[1:], "app-server")
}
