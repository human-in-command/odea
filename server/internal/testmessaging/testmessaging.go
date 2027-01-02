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
	return NewWithCrews(tx, repo, nil, auth, bus, clk)
}

func NewWithCrews(tx ports.TxManager, repo *postgres.MessagingRepo, crews *postgres.CrewRepo, auth messagingports.UserLookup, bus ports.EventBus, clk ports.Clock) *messagingapp.Service {
	return messagingapp.NewService(tx, messagingapp.Stores{
		TeamMembership:        repo,
		ThreadGrants:          repo,
		Availability:          repo,
		AgentResolution:       repo,
		AgentIdentity:         repo,
		PendingInvites:        repo,
		OfflineInvitations:    repo,
		ThreadQueries:         repo,
		ThreadWrites:          repo,
		ThreadLifecycle:       repo,
		ParticipantReads:      repo,
		ParticipantWrites:     repo,
		MessageReads:          repo,
		MessageWrites:         repo,
		Requests:              repo,
		OpenRequests:          repo,
		Announcements:         repo,
		Reactions:             repo,
		Wakeups:               repo,
		PlanWakeups:           postgres.CrewRepoFromMessaging(repo),
		Receipts:              repo,
		MessageDelivery:       repo,
		Conduct:               repo,
		Reminders:             repo,
		Decisions:             repo,
		RequestDetail:         repo,
		RequestLeave:          repo,
		ThreadDecisions:       repo,
		ThreadMetadataActions: repo,
		MessageHide:           repo,
		ThreadActivity:        repo,
		ThreadDetailData:      repo,
		ThreadTakeovers:       repo,
		ThreadShades:          repo,
		ThreadListViewer:      repo,
		ThreadListStats:       repo,
		ThreadListBundle:      repo,
		ThreadEntry:           repo,
		ThreadEntryRequests:   repo,
		ThreadState:           repo,
		ThreadSteps:           repo,
		StepsReminders:        repo,
		ThreadMandate:         repo,
		ThreadIdentities:      repo,
		ThreadInvites:         repo,
		ThreadMessagesContext: repo,
		MessagePayloadData:    repo,
		ThreadRead:            repo,
		ThreadView:            repo,
		StructureOrigins:      repo,
		SeatRequests:          repo,
		PlanThreadEntries:     repo,
		UIPostRecipient:       repo,
		UIPostContext:         repo,
		PublicAgentNames:      repo,
		ThreadZDR:             repo,
		CrewTemplates:         crews,
		SeatAddresses:         crews,
		QuestionTiming:        repo,
	}, auth, bus, clk)
}
