package opencode

// OpenCode's session (`ses_…`) is read from a turn's output, not assumed from the key.

import (
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

type persistedTurn = turnspine.Persisted

var errProcessExited = turnspine.ErrProcessExited

func (a *Agent) turnBusy(c *conversation) bool { return turnspine.TurnBusy(&a.Core, c) }

func (a *Agent) reconcileTurn(c *conversation) { turnspine.ReconcileTurn(&a.Core, c) }

func (a *Agent) alive(pid int, start string) bool {
	return turnspine.Alive(a.Machine, pid, start)
}

func (a *Agent) renderPersistedResume(c *conversation, ev *persistedTurn, output, errs string) {
	startedAt, _ := time.Parse(time.RFC3339Nano, ev.StartedAt)
	turnspine.RenderReadopted(&a.Core, c, ev, output, errs, startedAt)
}

func (a *Agent) renderFirstTurn(c *conversation, output string, errTurn error, errs string, startedAt time.Time) {
	turnspine.RenderFirstTurn(&a.Core, c, output, errTurn, errs, startedAt)
}

var (
	_ contract.TurnsInFlight = (*Agent)(nil)
	_ contract.ResumesTurns  = (*Agent)(nil)
)
