// Package testorchestration builds the orchestration service for tests backed by PostgreSQL.
package testorchestration

import (
	"odea/server/internal/adapters/postgres"
	messagingapp "odea/server/internal/app/messaging"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/ports"
	orchestrationports "odea/server/internal/ports/orchestration"
)

// New wires the orchestration service with every store served by repo, as the server does.
func New(
	tx ports.TxManager,
	repo *postgres.OrchestrationRepo,
	machines orchestrationports.MachineLookup,
	sessions orchestrationports.SessionStore,
	messaging *messagingapp.Service,
	bus ports.EventBus,
	clk ports.Clock,
) *orchestrationapp.Service {
	return orchestrationapp.NewService(tx, orchestrationapp.Stores{
		ToolAccounts:        repo,
		Installations:       repo,
		InstallAccounts:     repo,
		Launches:            repo,
		LaunchApprovals:     repo,
		Actions:             repo,
		Handoffs:            repo,
		HandoffCore:         repo,
		HandoffContext:      repo,
		HandoffReminders:    repo,
		WarmHibernate:       repo,
		ConnectorConfig:     repo,
		ConnectorBatch:      repo,
		Permissions:         repo,
		PermissionWaits:     repo,
		PermissionLifecycle: repo,
		Reconnect:           repo,
		MachineTokens:       repo,
		Delivery:            repo,
		DeliveryParity:      repo,
		Secrets:             repo,
		Compactions:         repo,
		Levels:              repo,
		LevelsPanel:         repo,
		Authz:               repo,
		Routing:             repo,
		AccountMerge:        repo,
		ProjectMarks:        repo,
		ThreadZDR:           repo,
	}, machines, sessions, messaging, bus, clk)
}
