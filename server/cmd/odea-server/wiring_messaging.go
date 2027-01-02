package main

import (
	"log/slog"

	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func newMessagingService(cfg config, logger *slog.Logger, clk ports.Clock, repos repositories, st stores) *messagingapp.Service {
	messagingSvc := messagingapp.NewService(repos.txMgr, messagingapp.Stores{
		TeamMembership:        repos.messaging,
		ThreadGrants:          repos.messaging,
		Availability:          repos.messaging,
		AgentResolution:       repos.messaging,
		AgentIdentity:         repos.messaging,
		PendingInvites:        repos.messaging,
		OfflineInvitations:    repos.messaging,
		ThreadQueries:         repos.messaging,
		ThreadWrites:          repos.messaging,
		ThreadLifecycle:       repos.messaging,
		ParticipantReads:      repos.messaging,
		ParticipantWrites:     repos.messaging,
		MessageReads:          repos.messaging,
		MessageWrites:         repos.messaging,
		Requests:              repos.messaging,
		OpenRequests:          repos.messaging,
		QuestionTiming:        repos.messaging,
		Announcements:         repos.messaging,
		Reactions:             repos.messaging,
		Wakeups:               repos.messaging,
		PlanWakeups:           repos.crews,
		Receipts:              repos.messaging,
		MessageDelivery:       repos.messaging,
		Conduct:               repos.messaging,
		Reminders:             repos.messaging,
		Decisions:             repos.messaging,
		RequestDetail:         repos.messaging,
		RequestLeave:          repos.messaging,
		ThreadDecisions:       repos.messaging,
		ThreadMetadataActions: repos.messaging,
		MessageHide:           repos.messaging,
		ThreadActivity:        repos.messaging,
		ThreadDetailData:      repos.messaging,
		ThreadTakeovers:       repos.messaging,
		ThreadShades:          repos.messaging,
		ThreadListViewer:      repos.messaging,
		ThreadListStats:       repos.messaging,
		ThreadListBundle:      repos.messaging,
		ThreadEntry:           repos.messaging,
		ThreadEntryRequests:   repos.messaging,
		ThreadState:           repos.messaging,
		ThreadSteps:           repos.messaging,
		StepsReminders:        repos.messaging,
		ThreadMandate:         repos.messaging,
		ThreadIdentities:      repos.messaging,
		ThreadInvites:         repos.messaging,
		ThreadMessagesContext: repos.messaging,
		MessagePayloadData:    repos.messaging,
		ThreadRead:            repos.messaging,
		ThreadView:            repos.messaging,
		StructureOrigins:      repos.messaging,
		PlanThreadEntries:     repos.messaging,
		UIPostRecipient:       repos.messaging,
		UIPostContext:         repos.messaging,
		PublicAgentNames:      repos.messaging,
		ThreadZDR:             repos.messaging,
		CrewTemplates:         repos.crews,
		SeatAddresses:         repos.crews,
		SeatRequests:          repos.messaging,
	}, repos.auth, st.eventBus, clk)
	conduct := domain.DefaultConductConfig()
	conduct.GoalReviewRefuseAt = cfg.GoalReviewRefuseAt
	messagingSvc.SetConductConfig(conduct)
	messagingSvc.SetConductRepository(repos.conduct)
	messagingSvc.SetLogger(logger)
	messagingSvc.SetLocation(cfg.Location)
	messagingSvc.SetSecretKeys(st.secretKeys)
	messagingSvc.SetWakeupPauses(repos.messaging)
	return messagingSvc
}
