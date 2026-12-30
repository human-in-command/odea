package main

import (
	"odea/server/internal/adapters/postgres"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/ports"
)

func newAuthService(clk ports.Clock, txMgr ports.TxManager, repo *postgres.AuthRepo, machines *postgres.MachineRepo, sessions *postgres.SessionRepo, gateways *postgres.GatewayRepo) *authapp.Service {
	return authapp.NewService(txMgr, authapp.Stores{
		Users:           repo,
		Provisioning:    repo,
		Sessions:        repo,
		Browsers:        repo,
		EmailAuth:       repo,
		Passkeys:        repo,
		PasskeySecurity: repo,
		AdminTelemetry:  repo,
		Feedback:        repo,
		Console:         repo,
		AdminRefusals:   repo,
		Machines:        machines,
		SessionsLookup:  sessions,
		Gateways:        gateways,
		AccountStates:   repo,
		AccessLinks:     repo,
		AccessLinkAudit: repo,
		AdminJournal:    repo,
	}, clk)
}
