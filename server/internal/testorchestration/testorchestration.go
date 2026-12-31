// Package testorchestration builds the orchestration, handoff and runtime services for tests backed by PostgreSQL.
package testorchestration

import (
	"odea/server/internal/adapters/postgres"
	handoffapp "odea/server/internal/app/handoff"
	messagingapp "odea/server/internal/app/messaging"
	orchestrationapp "odea/server/internal/app/orchestration"
	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/ports"
	handoffports "odea/server/internal/ports/handoff"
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
		Handoffs:            repo,
		AutoHandoffNotices:  repo,
		WarmHibernateCancel: repo,
		ConnectorConfig:     repo,
		InventoryChoices:    repo,
		AuditLog:            repo,
		TerminationRequests: repo,
		ToolConnections:     repo,
		MachineTokens:       repo,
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

// New wires the orchestration service with every store served by repo, and a handoff service, as the server does.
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
	orch := orchestrationapp.NewService(tx, stores, machines, sessionStore, messaging, bus, clk)
	NewHandoff(tx, repo, sessions, messaging, bus, clk, orch)
	return orch
}

func HandoffStores(repo *postgres.OrchestrationRepo) handoffapp.Stores {
	return handoffapp.Stores{
		HandoffInventory:   repo,
		Handoffs:           repo,
		HandoffReturns:     repo,
		HandoffCore:        repo,
		HandoffRelay:       repo,
		HandoffContext:     repo,
		HandoffReminders:   repo,
		AutoHandoffNotices: repo,
		WarmHibernate:      repo,
		Launches:           repo,
		Actions:            repo,
		Installations:      repo,
		ConnectorConfig:    repo,
		ToolAccounts:       repo,
		Quotas:             repo,
		ConnectorTelemetry: repo,
		Delivery:           repo,
		DeliveryState:      repo,
		Authz:              repo,
	}
}

func NewHandoff(
	tx ports.TxManager,
	repo *postgres.OrchestrationRepo,
	sessions *postgres.SessionRepo,
	messaging *messagingapp.Service,
	bus ports.EventBus,
	clk ports.Clock,
	orch *orchestrationapp.Service,
) *handoffapp.Service {
	var sessionStore handoffports.SessionStore
	if sessions != nil {
		sessionStore = sessions
	}
	handoffs := handoffapp.NewService(tx, HandoffStores(repo), sessionStore, messaging, bus, clk, orch)
	orch.SetHandoffs(handoffs)
	return handoffs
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
	handoffs *handoffapp.Service,
) *runtimeapp.Service {
	var sessionStore runtimeports.SessionStore
	if sessions != nil {
		sessionStore = sessions
	}
	return runtimeapp.NewService(tx, RuntimeStores(repo), sessionStore, messaging, bus, clk, handoffs, orch)
}

func NewHandoffAndRuntime(
	tx ports.TxManager,
	repo *postgres.OrchestrationRepo,
	sessions *postgres.SessionRepo,
	messaging *messagingapp.Service,
	bus ports.EventBus,
	clk ports.Clock,
	orch *orchestrationapp.Service,
) (*handoffapp.Service, *runtimeapp.Service) {
	handoffs := NewHandoff(tx, repo, sessions, messaging, bus, clk, orch)
	return handoffs, NewRuntime(tx, repo, sessions, messaging, bus, clk, orch, handoffs)
}
