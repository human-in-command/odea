package app_test

import (
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
)

func newTestMessagingService(tx ports.TxManager, repo any, auth messagingports.UserLookup, bus ports.EventBus, clk ports.Clock) *messagingapp.Service {
	var stores messagingapp.Stores
	if repo != nil {
		stores.TeamMembership, _ = repo.(messagingports.TeamMembershipRepository)
		stores.ThreadGrants, _ = repo.(messagingports.ThreadGrantRepository)
		stores.Availability, _ = repo.(messagingports.AvailabilityRepository)
		stores.AgentResolution, _ = repo.(messagingports.AgentResolutionRepository)
		stores.AgentIdentity, _ = repo.(messagingports.AgentIdentityRepository)
		stores.PendingInvites, _ = repo.(messagingports.PendingAgentInviteRepository)
		stores.OfflineInvitations, _ = repo.(messagingports.OfflineInvitationRepository)
		stores.ThreadQueries, _ = repo.(messagingports.ThreadQueryRepository)
		stores.ThreadWrites, _ = repo.(messagingports.ThreadWriteRepository)
		stores.ThreadLifecycle, _ = repo.(messagingports.ThreadLifecycleRepository)
		stores.ParticipantReads, _ = repo.(messagingports.ParticipantReadRepository)
		stores.ParticipantWrites, _ = repo.(messagingports.ParticipantWriteRepository)
		stores.MessageReads, _ = repo.(messagingports.MessageReadRepository)
		stores.MessageWrites, _ = repo.(messagingports.MessageWriteRepository)
		stores.Requests, _ = repo.(messagingports.RequestRepository)
		stores.OpenRequests, _ = repo.(messagingports.ThreadOpenRequestsRepository)
		stores.Announcements, _ = repo.(messagingports.AnnouncementRepository)
		stores.Reactions, _ = repo.(messagingports.ReactionRepository)
		stores.Wakeups, _ = repo.(messagingports.WakeupRepository)
		stores.Receipts, _ = repo.(messagingports.ReceiptRepository)
		stores.MessageDelivery, _ = repo.(messagingports.MessageDeliveryRepository)
		stores.Conduct, _ = repo.(messagingports.GovernanceConductRepository)
		stores.GoalReminders, _ = repo.(messagingports.GoalReminderCounter)
		stores.Decisions, _ = repo.(messagingports.DecisionRepository)
		stores.RequestDetail, _ = repo.(messagingports.RequestDetailRepository)
		stores.ThreadDecisions, _ = repo.(messagingports.ThreadDecisionsRepository)
		stores.ThreadMetadataActions, _ = repo.(messagingports.ThreadMetadataActionsRepository)
		stores.MessageHide, _ = repo.(messagingports.MessageHideRepository)
		stores.ThreadActivity, _ = repo.(messagingports.ThreadActivityRepository)
		stores.ThreadDetailData, _ = repo.(messagingports.ThreadDetailDataRepository)
		stores.ThreadTakeovers, _ = repo.(messagingports.ThreadTakeoverRepository)
		stores.ThreadListViewer, _ = repo.(messagingports.ThreadListViewerRepository)
		stores.ThreadListStats, _ = repo.(messagingports.ThreadListStatsRepository)
		stores.ThreadListBundle, _ = repo.(messagingports.ThreadListBundleRepository)
		stores.ThreadEntry, _ = repo.(messagingports.ThreadEntryRepository)
		stores.ThreadEntryRequests, _ = repo.(messagingports.ThreadEntryRequestsRepository)
		stores.ThreadSteps, _ = repo.(messagingports.ThreadStepRepository)
		stores.ThreadMandate, _ = repo.(messagingports.ThreadMandateRepository)
		stores.ThreadIdentities, _ = repo.(messagingports.ThreadIdentityLookupRepository)
		stores.ThreadInvites, _ = repo.(messagingports.ThreadInvitesDeliveryRepository)
		stores.ThreadMessagesContext, _ = repo.(messagingports.ThreadMessagesContextRepository)
		stores.MessagePayloadData, _ = repo.(messagingports.MessagePayloadDataRepository)
		stores.ThreadRead, _ = repo.(messagingports.ThreadReadRepository)
		stores.ThreadView, _ = repo.(messagingports.ThreadViewRepository)
		stores.UIPostRecipient, _ = repo.(messagingports.UIPostRecipientRepository)
		stores.UIPostContext, _ = repo.(messagingports.UIPostContextRepository)
		stores.PublicAgentNames, _ = repo.(ports.PublicAgentNameResolver)
		stores.ThreadZDR, _ = repo.(ports.ThreadZDRRepository)
	}
	return messagingapp.NewService(tx, stores, auth, bus, clk)
}
