// Package testorchestration builds the launch, tool accounts, handoff and runtime services for tests backed by PostgreSQL.
package testorchestration

import (
	"odea/server/internal/adapters/postgres"
	handoffapp "odea/server/internal/app/handoff"
	launchapp "odea/server/internal/app/launch"
	messagingapp "odea/server/internal/app/messaging"
	runtimeapp "odea/server/internal/app/runtime"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/ports"
	handoffports "odea/server/internal/ports/handoff"
	launchports "odea/server/internal/ports/launch"
	runtimeports "odea/server/internal/ports/runtime"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
)

// Stores returns launchapp.Stores wired to every repository port
// implemented by repo.
func Stores(repo *postgres.OrchestrationRepo) launchapp.Stores {
	return launchapp.Stores{
		ToolAccounts:        repo,
		Quotas:              repo,
		Installations:       repo,
		MajorConfirmations:  repo,
		Launches:            repo,
		SpawnAttach:         repo,
		LaunchApprovals:     repo,
		Actions:             repo,
		SpawnActions:        repo,
		Handoffs:            repo,
		AutoHandoffNotices:  repo,
		WarmHibernateCancel: repo,
		ConnectorConfig:     repo,
		TerminationRequests: repo,
		ToolConnections:     repo,
		DeliveryState:       repo,
		Authz:               repo,
		Routing:             repo,
		ThreadZDR:           repo,
		Relief:              repo,
		Seats:               repo,
		LaunchRefusals:      repo,
		OwnerSeats:          repo,
	}
}

func ToolAccountStores(repo *postgres.OrchestrationRepo) toolaccountsapp.Stores {
	return toolaccountsapp.Stores{
		ToolAccounts:       repo,
		Quotas:             repo,
		Installations:      repo,
		InstallAccounts:    repo,
		MachineAccess:      repo,
		ManagedCredentials: repo,
		Requests:           repo,
		ThreadLines:        repo,
		Requesters:         repo,
		Launches:           repo,
		Actions:            repo,
		ConnectorConfig:    repo,
		InventoryChoices:   repo,
		AuditLog:           repo,
		ToolConnections:    repo,
		MachineTokens:      repo,
		DeliveryState:      repo,
		LevelOverrides:     repo,
		Levels:             repo,
		LevelsPanel:        repo,
		Routing:            repo,
		AccountMerge:       repo,
		ProjectMarks:       repo,
	}
}

type machineLookup interface {
	launchports.MachineLookup
	toolaccountsports.MachineLookup
}

// New wires the launch service with every store served by repo, and a handoff service, as the server does.
func New(
	tx ports.TxManager,
	repo *postgres.OrchestrationRepo,
	machines machineLookup,
	sessions *postgres.SessionRepo,
	messaging *messagingapp.Service,
	bus ports.EventBus,
	clk ports.Clock,
) *launchapp.Service {
	var sessionStore launchports.SessionStore
	stores := Stores(repo)
	if sessions != nil {
		sessionStore = sessions
		stores.SessionMetadata = sessions
	}
	accounts := toolaccountsapp.NewService(tx, ToolAccountStores(repo), machines, sessionStore, bus, clk)
	launches := launchapp.NewService(tx, stores, accounts, machines, sessionStore, messaging, bus, clk)
	NewHandoff(tx, repo, sessions, messaging, bus, clk, launches)
	return launches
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
		WakeWaits:          repo,
		LaunchFallback:     repo,
		LaunchRefusals:     repo,
		Sleeping:           repo,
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
	launches *launchapp.Service,
) *handoffapp.Service {
	var sessionStore handoffports.SessionStore
	if sessions != nil {
		sessionStore = sessions
	}
	handoffs := handoffapp.NewService(tx, HandoffStores(repo), sessionStore, messaging, bus, clk, launches)
	launches.SetHandoffs(handoffs)
	launches.ToolAccounts().SetHibernatedWakeRetrier(handoffs)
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
	launches *launchapp.Service,
	handoffs *handoffapp.Service,
) *runtimeapp.Service {
	var sessionStore runtimeports.SessionStore
	if sessions != nil {
		sessionStore = sessions
	}
	return runtimeapp.NewService(tx, RuntimeStores(repo), sessionStore, messaging, bus, clk, handoffs, launches)
}

func NewHandoffAndRuntime(
	tx ports.TxManager,
	repo *postgres.OrchestrationRepo,
	sessions *postgres.SessionRepo,
	messaging *messagingapp.Service,
	bus ports.EventBus,
	clk ports.Clock,
	launches *launchapp.Service,
) (*handoffapp.Service, *runtimeapp.Service) {
	handoffs := NewHandoff(tx, repo, sessions, messaging, bus, clk, launches)
	return handoffs, NewRuntime(tx, repo, sessions, messaging, bus, clk, launches, handoffs)
}
