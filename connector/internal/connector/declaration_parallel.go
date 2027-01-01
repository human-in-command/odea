package connector

import "odea/connector/internal/contract"

// Always sent, false for a tool that does not declare it: the server never has to guess from a
// tool name.
func parallelAccountsDeclared(t contract.Tool) *bool {
	v := contract.ToolSupportsParallelAccounts(t)
	return &v
}
