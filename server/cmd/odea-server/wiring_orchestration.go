package main

import (
	"log/slog"

	contentapp "odea/server/internal/app/content"
	messagingapp "odea/server/internal/app/messaging"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/ports"
)

func newOrchestrationService(
	logger *slog.Logger,
	clk ports.Clock,
	repos repositories,
	st stores,
	messagingSvc *messagingapp.Service,
	contentSvc *contentapp.Service,
) *orchestrationapp.Service {
	orchestrationSvc := orchestrationapp.NewService(repos.txMgr, orchestrationapp.Stores{
		ToolAccounts:        repos.orchestration,
		Quotas:              repos.orchestration,
		Installations:       repos.orchestration,
		InstallAccounts:     repos.orchestration,
		MachineAccess:       repos.orchestration,
		ManagedCredentials:  repos.orchestration,
		Launches:            repos.orchestration,
		SpawnAttach:         repos.orchestration,
		LaunchApprovals:     repos.orchestration,
		Actions:             repos.orchestration,
		SpawnActions:        repos.orchestration,
		Handoffs:            repos.orchestration,
		AutoHandoffNotices:  repos.orchestration,
		WarmHibernateCancel: repos.orchestration,
		ConnectorConfig:     repos.orchestration,
		InventoryChoices:    repos.orchestration,
		AuditLog:            repos.orchestration,
		TerminationRequests: repos.orchestration,
		ToolConnections:     repos.orchestration,
		MachineTokens:       repos.orchestration,
		DeliveryState:       repos.orchestration,
		LevelOverrides:      repos.orchestration,
		Levels:              repos.orchestration,
		LevelsPanel:         repos.orchestration,
		Authz:               repos.orchestration,
		Routing:             repos.orchestration,
		AccountMerge:        repos.orchestration,
		SessionMetadata:     repos.session,
		ProjectMarks:        repos.orchestration,
		ThreadZDR:           repos.orchestration,
	}, repos.machine, repos.session, messagingSvc, st.eventBus, clk)
	orchestrationSvc.SetContentService(contentSvc)
	orchestrationSvc.SetSecretKeys(st.secretKeys)
	orchestrationSvc.SetLogger(logger)
	return orchestrationSvc
}
