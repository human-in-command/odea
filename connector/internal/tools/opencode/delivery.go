package opencode

import (
	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

type entry = turnspine.Entry

func (a *Agent) OpenDelivery(s *contract.LocalSession, sig contract.Signal) (contract.Delivery, error) {
	return turnspine.OpenDelivery(&a.Core, a, s, sig)
}

func (a *Agent) Pulse(key string) (bool, string, bool) {
	a.Mu.Lock()
	c := a.Convs[key]
	finished := c == nil || c.SpineTerminated()
	inTurn := !finished && turnspine.TurnBusy(&a.Core, c)
	a.Mu.Unlock()
	if finished {
		return false, "conversation " + key + " ended by Odea", true
	}
	if a.conversationOf(c) != "" {
		return true, "conversation resumed by connector on each message", false
	}
	if inTurn {
		return true, "first turn in progress", false
	}
	return false, "launch " + key + ": first turn ended without an OpenCode session to resume", false
}

func (a *Agent) DetailText() string {
	return "by the machine connector: each message batch resumes the conversation " +
		"(opencode run --session)"
}

var (
	_ contract.Tool                       = (*Agent)(nil)
	_ contract.Launches                   = (*Agent)(nil)
	_ contract.Terminates                 = (*Agent)(nil)
	_ contract.Delivers                   = (*Agent)(nil)
	_ contract.ReadsContext               = (*Agent)(nil)
	_ contract.ReadsModel                 = (*Agent)(nil)
	_ contract.ReadsTurnState             = (*Agent)(nil)
	_ contract.ReadsActivity              = (*Agent)(nil)
	_ contract.ReadsTokens                = (*Agent)(nil)
	_ contract.ReportsExhaustedPlan       = (*Agent)(nil)
	_ contract.ReportsScopedExhaustedPlan = (*Agent)(nil)
	_ contract.AccountSecretConsumer      = (*Agent)(nil)
	_ contract.ModelCatalog               = (*Agent)(nil)
	_ contract.ModelsRefresher            = (*Agent)(nil)
	_ contract.MultiAccountCatalog        = (*Agent)(nil)
	_ contract.ParallelAccounts           = (*Agent)(nil)
	_ contract.TurnsInFlight              = (*Agent)(nil)
	_ contract.ResumesTurns               = (*Agent)(nil)
)
