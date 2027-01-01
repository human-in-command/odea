package dsh

import (
	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

type persistedTurn = turnspine.Persisted

var errProcessExited = turnspine.ErrProcessExited

func (a *Agent) alreadyAcked(key, id string) bool { return turnspine.AlreadyAcked(&a.Core, key, id) }

var (
	_ contract.TurnsInFlight = (*Agent)(nil)
	_ contract.ResumesTurns  = (*Agent)(nil)
)
