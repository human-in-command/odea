package local

import "odea/connector/internal/contract"

// CallerFacts holds the facts checked after Pick found a session (#1641).
type CallerFacts struct {
	Link             CallerLink
	ProofMatches     bool
	ShellLink        contract.ShellLink
	BelowToolProcess bool
}
