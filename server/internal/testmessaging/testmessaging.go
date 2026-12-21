// Package testmessaging builds the messaging service for tests backed by PostgreSQL.
package testmessaging

import (
	"odea/server/internal/adapters/postgres"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
)

// New wires the messaging service with every store served by repo, as the server does.
func New(tx ports.TxManager, repo *postgres.MessagingRepo, auth messagingports.UserLookup, bus ports.EventBus, clk ports.Clock) *messagingapp.Service {
	return messagingapp.NewService(tx, messagingapp.Stores{
		TeamScope:          repo,
		Availability:       repo,
		Agents:             repo,
		Invitations:        repo,
		Threads:            repo,
		Participants:       repo,
		Messages:           repo,
		Requests:           repo,
		Announcements:      repo,
		Reactions:          repo,
		Wakeups:            repo,
		Receipts:           repo,
		Conduct:            repo,
		Decisions:          repo,
		RequestDetail:      repo,
		ThreadDecisions:    repo,
		ThreadActions:      repo,
		ThreadActivity:     repo,
		ThreadDetailList:   repo,
		ThreadEntryMandate: repo,
		ThreadIdentities:   repo,
		ThreadInvites:      repo,
		ThreadMessages:     repo,
		ThreadRead:         repo,
		ThreadView:         repo,
		UIMessagePost:      repo,
		PublicAgentNames:   repo,
		ThreadZDR:          repo,
	}, auth, bus, clk)
}
