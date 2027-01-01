package grok

// The resumption source is grok-specific: the session UUID read from a turn's output, else the
// UUID fixed at spawn (conversationOf).

import (
	"time"

	"odea/connector/internal/tools/turnspine"
)

type persistedTurn = turnspine.Persisted

var errProcessExited = turnspine.ErrProcessExited

func (a *Agent) turnBusy(c *conversation) bool { return turnspine.TurnBusy(&a.Core, c) }

func (a *Agent) reconcileTurn(c *conversation) { turnspine.ReconcileTurn(&a.Core, c) }

func (a *Agent) renderFirstTurn(c *conversation, output string, errTurn error, errs string, startedAt time.Time) {
	turnspine.RenderFirstTurn(&a.Core, c, output, errTurn, errs, startedAt)
}
