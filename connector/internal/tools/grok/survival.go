package grok

// The resumption source is grok-specific: the session UUID read from a turn's output, else the
// UUID fixed at spawn (conversationOf).

import (
	"os"
	"path/filepath"
	"time"

	"odea/connector/internal/state"
	"odea/connector/internal/tools/turnspine"
)

type persistedTurn = turnspine.Persisted

var errProcessExited = turnspine.ErrProcessExited

func (a *Agent) turnBusy(c *conversation) bool { return turnspine.TurnBusy(&a.Core, c) }

func (a *Agent) reconcileTurn(c *conversation) { turnspine.ReconcileTurn(&a.Core, c) }

func (a *Agent) renderFirstTurn(c *conversation, output string, errTurn error, errs string, startedAt time.Time) {
	turnspine.RenderFirstTurn(&a.Core, c, output, errTurn, errs, startedAt)
}

// Private 0600 file: the prompt stays off the command line, readable by every local user.
// Deleted with the turn's outputs, also after a restart.
func (a *Agent) writePromptFile(unit, prompt string) (string, error) {
	d := a.SpineTurnsRoot()
	if err := os.MkdirAll(d, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(d, state.Safe(unit)+".prompt")
	if err := os.WriteFile(path, []byte(prompt), 0o600); err != nil {
		return "", err
	}
	return path, nil
}
