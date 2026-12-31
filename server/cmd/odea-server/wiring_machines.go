package main

import (
	"log/slog"

	"odea/server/internal/adapters/postgres"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/ports"
)

func newEnrollmentService(clk ports.Clock, txMgr ports.TxManager, users *postgres.AuthRepo, repo *postgres.MachineRepo) *machinesapp.EnrollmentService {
	return machinesapp.NewEnrollmentService(txMgr, users, machinesapp.EnrollmentStores{
		Machines:           repo,
		Tokens:             repo,
		Lifecycle:          repo,
		Enrollments:        repo,
		Decisions:          repo,
		Codes:              repo,
		NameChecks:         repo,
		Installed:          repo,
		InstallationTokens: repo,
	}, clk)
}

func newMachinesService(logger *slog.Logger, txManager ports.TxManager, repo *postgres.MachineRepo) *machinesapp.Service {
	return machinesapp.NewService(machinesapp.Stores{
		Machines:          repo,
		Overview:          repo,
		OverviewInventory: repo,
		OverviewAccounts:  repo,
		RepoApprovals:     repo,
		RepoInventory:     repo,
		RepoProposals:     repo,
		AdminDetails:      repo,
		ToolUpdates:       repo,
		ProjectCommands:   repo,
		Tx:                txManager,
		Logger:            logger,
	})
}
