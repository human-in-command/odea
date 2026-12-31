package dsh

import (
	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

func (a *Agent) OpenDelivery(s *contract.LocalSession, sig contract.Signal) (contract.Delivery, error) {
	return turnspine.OpenDelivery(&a.Core, a, s, sig)
}

func (a *Agent) DetailText() string {
	return "by the machine connector: each message batch is one dsh headless --json turn resuming the session (--session-id)"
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
	_ contract.ModelCatalog               = (*Agent)(nil)
	_ contract.AccountProvider            = (*Agent)(nil)
	_ contract.MultiAccountCatalog        = (*Agent)(nil)
	_ contract.AccountSecretConsumer      = (*Agent)(nil)
	_ contract.TurnsInFlight              = (*Agent)(nil)
	_ contract.ResumesTurns               = (*Agent)(nil)
	_ contract.DeclaredByConnector        = (*Agent)(nil)
	_ contract.WelcomeSheetByConnector    = (*Agent)(nil)
	_ contract.TrustByConnector           = (*Agent)(nil)
	_ contract.RepositoryApproval         = (*Agent)(nil)
	_ contract.ApprovalJudge              = (*Agent)(nil)
	_ contract.DeclarationFields          = (*Agent)(nil)
	_ contract.ToolGaps                   = (*Agent)(nil)
	_ contract.DeliveryProperties         = (*Agent)(nil)
	_ contract.TestedRange                = (*Agent)(nil)
)
