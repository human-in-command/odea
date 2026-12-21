package httpapi_test

import (
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/ports"
	sessionports "odea/server/internal/ports/session"
)

// sessionStubPorts groups the session ports that a test stub may embed.
type sessionStubPorts interface {
	sessionports.Lifecycle
	sessionports.Queries
}

// newTestSessionService wires the session service with every port the stub
// implements, the way the production wiring does with the database adapter.
func newTestSessionService(tx ports.TxManager, repo sessionStubPorts, eph ports.EphemeralStore, clk ports.Clock, version string) *sessionapp.Service {
	stores := sessionapp.Stores{Lifecycle: repo, Queries: repo}
	stores.News, _ = repo.(sessionports.AgentNewsRepository)
	stores.Welcome, _ = repo.(sessionports.WelcomeRepository)
	stores.Activity, _ = repo.(sessionports.SessionActivityRepository)
	stores.Capabilities, _ = repo.(sessionports.SessionCapabilitiesRepository)
	stores.Pulse, _ = repo.(sessionports.SessionPulseRepository)
	stores.Support, _ = repo.(sessionports.SessionSupportRepository)
	stores.UIList, _ = repo.(sessionports.SessionUIListRepository)
	stores.Usage, _ = repo.(sessionports.SessionUsageRepository)
	stores.UsageBatch, _ = repo.(sessionports.SessionUsageBatchRepository)
	stores.AdminMeta, _ = repo.(sessionports.ConnectorSessionMetaRepository)
	stores.ThreadZDR, _ = repo.(ports.ThreadZDRRepository)
	return sessionapp.NewService(tx, stores, eph, clk, version)
}
