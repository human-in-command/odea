package pi

import (
	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

type persistedTurn = turnspine.Persisted

var errProcessExited = turnspine.ErrProcessExited

func (a *Agent) concludeTurn(c *conversation) { turnspine.ConcludeTurn(a, c) }

var (
	_ contract.TurnsInFlight = (*Agent)(nil)
	_ contract.ResumesTurns  = (*Agent)(nil)
)
