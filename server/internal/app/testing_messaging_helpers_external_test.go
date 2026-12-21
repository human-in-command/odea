package app_test

import (
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
)

// newTestMessagingService wires messagingapp.Service with every messaging port implemented by repo.
func newTestMessagingService(tx ports.TxManager, repo any, auth messagingports.UserLookup, bus ports.EventBus, clk ports.Clock) *messagingapp.Service {
	var stores messagingapp.Stores
	if repo != nil {
		stores.TeamScope, _ = repo.(messagingports.TeamScopeRepository)
		stores.Availability, _ = repo.(messagingports.AvailabilityRepository)
		stores.Agents, _ = repo.(messagingports.AgentLookupRepository)
		stores.Invitations, _ = repo.(messagingports.InvitationRepository)
		stores.Threads, _ = repo.(messagingports.ThreadRepository)
		stores.Participants, _ = repo.(messagingports.ParticipantRepository)
		stores.Messages, _ = repo.(messagingports.MessageRepository)
		stores.Requests, _ = repo.(messagingports.RequestRepository)
		stores.Announcements, _ = repo.(messagingports.AnnouncementRepository)
		stores.Reactions, _ = repo.(messagingports.ReactionRepository)
		stores.Wakeups, _ = repo.(messagingports.WakeupRepository)
		stores.Receipts, _ = repo.(messagingports.ReceiptDeliveryRepository)
		stores.Conduct, _ = repo.(messagingports.GovernanceConductRepository)
		stores.Decisions, _ = repo.(messagingports.DecisionRepository)
		stores.RequestDetail, _ = repo.(messagingports.RequestDetailRepository)
		stores.ThreadDecisions, _ = repo.(messagingports.ThreadDecisionsRepository)
		stores.ThreadActions, _ = repo.(messagingports.ThreadActionsRepository)
		stores.ThreadActivity, _ = repo.(messagingports.ThreadActivityRepository)
		stores.ThreadDetailList, _ = repo.(messagingports.ThreadDetailListRepository)
		stores.ThreadEntryMandate, _ = repo.(messagingports.ThreadEntryMandateRepository)
		stores.ThreadIdentities, _ = repo.(messagingports.ThreadIdentityLookupRepository)
		stores.ThreadInvites, _ = repo.(messagingports.ThreadInvitesDeliveryRepository)
		stores.ThreadMessages, _ = repo.(messagingports.ThreadMessagesDataRepository)
		stores.ThreadRead, _ = repo.(messagingports.ThreadReadRepository)
		stores.ThreadView, _ = repo.(messagingports.ThreadViewRepository)
		stores.UIMessagePost, _ = repo.(messagingports.UIMessagePostRepository)
		stores.PublicAgentNames, _ = repo.(ports.PublicAgentNameResolver)
		stores.ThreadZDR, _ = repo.(ports.ThreadZDRRepository)
	}
	return messagingapp.NewService(tx, stores, auth, bus, clk)
}
