package connector

import "odea/connector/internal/contract"

// parallelAccountsDeclared is the fact a tool declares about running several
// accounts at once. It is always sent, false for a tool that does not declare
// it, so the server never has to guess from a tool name.
func parallelAccountsDeclared(t contract.Tool) *bool {
	v := contract.ToolSupportsParallelAccounts(t)
	return &v
}
