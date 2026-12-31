// Package testorchestration builds the orchestration and runtime services for tests backed by PostgreSQL.
package testorchestration

import (
	"odea/server/internal/adapters/postgres"
	messagingapp "odea/server/internal/app/messaging"
	orchestrationapp "odea/server/internal/app/orchestration"
	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/ports"
	orchestrationports "odea/server/internal/ports/orchestration"
	runtimeports "odea/server/internal/ports/runtime"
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
		AuditLog:            repo,
		TerminationRequests: repo,
		ToolConnections:     repo,
		MachineTokens:       repo,
		Delivery:            repo,
		DeliveryState:       repo,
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

func RuntimeStores(repo *postgres.OrchestrationRepo) runtimeapp.Stores {
	return runtimeapp.Stores{
		ConnectorTelemetry:  repo,
		ConnectorBatch:      repo,
		Installations:       repo,
		SpawnActions:        repo,
		Permissions:         repo,
		PermissionWaits:     repo,
		PermissionLifecycle: repo,
		Reconnect:           repo,
		Delivery:            repo,
		DeliveryState:       repo,
		DeliveryParity:      repo,
		TurnWaits:           repo,
		Secrets:             repo,
		Compactions:         repo,
	}
}

func NewRuntime(
	tx ports.TxManager,
	repo *postgres.OrchestrationRepo,
	sessions *postgres.SessionRepo,
	messaging *messagingapp.Service,
	bus ports.EventBus,
	clk ports.Clock,
	orch *orchestrationapp.Service,
) *runtimeapp.Service {
	var sessionStore runtimeports.SessionStore
	if sessions != nil {
		sessionStore = sessions
	}
	return runtimeapp.NewService(tx, RuntimeStores(repo), sessionStore, messaging, bus, clk, orch, orch)
}
