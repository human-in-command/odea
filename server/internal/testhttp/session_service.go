package testhttp

import (
	"odea/server/internal/adapters/postgres"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/ports"
)

// NewTestSessionService wires the session service on the database adapter,
// the way the production wiring does.
func NewTestSessionService(tx ports.TxManager, repo *postgres.SessionRepo, presence ports.PresenceStore, clk ports.Clock, version string) *sessionapp.Service {
	return sessionapp.NewService(tx, sessionapp.Stores{
		Lifecycle:      repo,
		Bindings:       repo,
		Queries:        repo,
		News:           repo,
		WelcomeContext: repo,
		WelcomeSeats:   repo,
		WelcomeInbox:   repo,
		Activity:       repo,
		Capabilities:   repo,
		Pulse:          repo,
		PulseWakeups:   repo,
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
	}, presence, clk, version)
}
