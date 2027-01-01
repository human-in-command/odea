package main

import (
	"log/slog"

	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/ports"
)

func newToolAccountsService(
	logger *slog.Logger,
	clk ports.Clock,
	repos repositories,
	backends stores,
) *toolaccountsapp.Service {
	toolAccountsSvc := toolaccountsapp.NewService(repos.txMgr, toolaccountsapp.Stores{
		KeyCredit:          repos.keyCredit,
		ToolAccounts:       repos.orchestration,
		Quotas:             repos.orchestration,
		Installations:      repos.orchestration,
		InstallAccounts:    repos.orchestration,
		MachineAccess:      repos.orchestration,
		ManagedCredentials: repos.orchestration,
		Requests:           repos.orchestration,
		Requesters:         repos.orchestration,
		CredentialVault:    repos.ui,
		ThreadLines:        repos.orchestration,
		Launches:           repos.orchestration,
		Actions:            repos.orchestration,
		ConnectorConfig:    repos.orchestration,
		InventoryChoices:   repos.orchestration,
		AuditLog:           repos.orchestration,
		ToolConnections:    repos.orchestration,
		MachineTokens:      repos.orchestration,
		DeliveryState:      repos.orchestration,
		LevelOverrides:     repos.orchestration,
		Levels:             repos.orchestration,
		LevelsPanel:        repos.orchestration,
		Routing:            repos.orchestration,
		AccountMerge:       repos.orchestration,
		ProjectMarks:       repos.orchestration,
	}, repos.machine, repos.session, backends.eventBus, clk)
	toolAccountsSvc.SetSecretKeys(backends.secretKeys)
	toolAccountsSvc.SetLogger(logger)
	return toolAccountsSvc
}
