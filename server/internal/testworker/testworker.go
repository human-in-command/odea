// Package testworker builds the worker service for tests backed by PostgreSQL.
package testworker

import (
	"log/slog"

	"odea/server/internal/adapters/postgres"
	workerapp "odea/server/internal/app/worker"
	"odea/server/internal/ports"
)

// New wires the worker service with every store served by repo, as the server does.
func New(
	tx ports.TxManager,
	repo *postgres.WorkerRepo,
	bus ports.EventBus,
	ephemeral interface {
		ports.PresenceStore
		ports.KVStore
		ports.ExpiryPurger
	},
	clk ports.Clock,
	logger *slog.Logger,
	cfg workerapp.Config,
) *workerapp.Service {
	return workerapp.NewService(tx, workerapp.Stores{
		Locks:              repo,
		ThreadOutputs:      repo,
		Wakeups:            repo,
		Gateways:           repo,
		Secrets:            repo,
		SecretApprovals:    repo,
		Actions:            repo,
		CreditRead:         repo,
		CreditOwnerConfig:  repo,
		CreditArbitration:  repo,
		CreditRescue:       repo,
		CreditHandoffCtx:   repo,
		ParentOutage:       repo,
		ThreadlessSessions: repo,
		SilentLaunches:     repo,
		DeckFilings:        repo,
		WarmHibernate:      repo,
		ThreadFreshness:    repo,
		AgentlessThreads:   repo,
		ThreadEndings:      repo,
		SessionExpiry:      repo,
		HandoffSweep:       repo,
		HandoffActionSweep: repo,
		Cleanup:            repo,
		AccessExpiry:       repo,
		StuckSessions:      repo,
		ProjectMarks:       repo,
		ThreadZDR:          repo,
	}, bus, ephemeral, clk, logger, cfg)
}
