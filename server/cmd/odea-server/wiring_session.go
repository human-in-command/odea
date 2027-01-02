package main

import (
	"odea/server/internal/adapters/postgres"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/ports"
)

func newSessionService(clk ports.Clock, txMgr ports.TxManager, repo *postgres.SessionRepo, secrets *postgres.SessionSecretRepo, orchRepo *postgres.OrchestrationRepo, observations *postgres.StructureObservationRepo, presence ports.PresenceStore) *sessionapp.Service {
	return sessionapp.NewService(txMgr, sessionapp.Stores{
		Lifecycle:      repo,
		Bindings:       repo,
		Invitations:    repo,
		Queries:        repo,
		Secrets:        secrets,
		News:           repo,
		WelcomeContext: repo,
		WelcomeSeats:   repo,
		WelcomeInbox:   repo,
		Activity:       repo,
		Capabilities:   repo,
		Pulse:          repo,
		PulseWakeups:   repo,
		OpenSeats:      observations,
		ThreadTeam:     repo,
		Support:        repo,
		Candidates:     repo,
		UIList:         repo,
		Takeovers:      repo,
		Shades:         repo,
		Usage:          repo,
		LaunchUsage:    repo,
		AccountUsage:   repo,
		UsageBatch:     repo,
		AdminMeta:      repo,
		ThreadZDR:      repo,
		Installations:  orchRepo,
	}, presence, clk, ServerVersion)
}
