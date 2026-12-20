package pi

// Turn survival lives in the shared spine (tools/turnspine);
// the names the callers and tests use stay here as thin wrappers.

import (
	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

// The shared types, under the pi names.
type persistedTurn = turnspine.Persisted

var errProcessExited = turnspine.ErrProcessExited

func (a *Agent) concludeTurn(c *conversation) { turnspine.ConcludeTurn(a, c) }

var (
	_ contract.TurnsInFlight = (*Agent)(nil)
	_ contract.ResumesTurns  = (*Agent)(nil)
)
