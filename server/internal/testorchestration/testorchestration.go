// Package testorchestration builds the orchestration service for tests backed by PostgreSQL.
package testorchestration

import (
	"odea/server/internal/adapters/postgres"
	messagingapp "odea/server/internal/app/messaging"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/ports"
	orchestrationports "odea/server/internal/ports/orchestration"
)

// Stores returns orchestrationapp.Stores wired to every repository port
// implemented by repo.
func Stores(repo *postgres.OrchestrationRepo) orchestrationapp.Stores {
	return orchestrationapp.Stores{
		ToolAccounts:        repo,
		Quotas:              repo,
		Installations:       repo,
		InstallAccounts:     repo,
		MachineAccess:       repo,
		ManagedCredentials:  repo,
		Launches:            repo,
		SpawnAttach:         repo,
		LaunchApprovals:     repo,
		Actions:             repo,
		SpawnActions:        repo,
		HandoffInventory:    repo,
		Handoffs:            repo,
		HandoffReturns:      repo,
		HandoffCore:         repo,
		HandoffRelay:        repo,
		HandoffContext:      repo,
		HandoffReminders:    repo,
		AutoHandoffNotices:  repo,
		WarmHibernate:       repo,
		WarmHibernateCancel: repo,
		ConnectorConfig:     repo,
		InventoryChoices:    repo,
		ConnectorTelemetry:  repo,
		ConnectorBatch:      repo,
		Permissions:         repo,
		PermissionWaits:     repo,
		TerminationRequests: repo,
		PermissionLifecycle: repo,
		ToolConnections:     repo,
		Reconnect:           repo,
		MachineTokens:       repo,
		Delivery:            repo,
		DeliveryState:       repo,
		TurnWaits:           repo,
		DeliveryParity:      repo,
		Secrets:             repo,
		Compactions:         repo,
		LevelOverrides:      repo,
		Levels:              repo,
		LevelsPanel:         repo,
		Authz:               repo,
		Routing:             repo,
		AccountMerge:        repo,
		ProjectMarks:        repo,
		ThreadZDR:           repo,
	}
}

// New wires the orchestration service with every store served by repo, as the server does.
func New(
	tx ports.TxManager,
	repo *postgres.OrchestrationRepo,
	machines orchestrationports.MachineLookup,
	sessions *postgres.SessionRepo,
	messaging *messagingapp.Service,
	bus ports.EventBus,
	clk ports.Clock,
) *orchestrationapp.Service {
	var sessionStore orchestrationports.SessionStore
	stores := Stores(repo)
	if sessions != nil {
		sessionStore = sessions
		stores.SessionMetadata = sessions
	}
	return orchestrationapp.NewService(tx, stores, machines, sessionStore, messaging, bus, clk)
}
