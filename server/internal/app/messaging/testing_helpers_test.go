package messaging

import (
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
)

type testAllMessagingPorts interface {
	messagingports.TeamScopeRepository
	messagingports.AvailabilityRepository
	messagingports.AgentLookupRepository
	messagingports.InvitationRepository
	messagingports.ThreadRepository
	messagingports.ParticipantRepository
	messagingports.MessageRepository
	messagingports.RequestRepository
	messagingports.AnnouncementRepository
	messagingports.ReactionRepository
	messagingports.WakeupRepository
	messagingports.ReceiptDeliveryRepository
	messagingports.GovernanceConductRepository
	messagingports.DecisionRepository
	messagingports.RequestDetailRepository
	messagingports.ThreadDecisionsRepository
	messagingports.ThreadActionsRepository
	messagingports.ThreadActivityRepository
	messagingports.ThreadDetailListRepository
	messagingports.ThreadEntryMandateRepository
	messagingports.ThreadIdentityLookupRepository
	messagingports.ThreadInvitesDeliveryRepository
	messagingports.ThreadMessagesDataRepository
	messagingports.ThreadReadRepository
	messagingports.ThreadViewRepository
	messagingports.UIMessagePostRepository
	ports.PublicAgentNameResolver
	ports.ThreadZDRRepository
}

// newTestService wires Service with every messaging port implemented by repo.
func newTestService(tx ports.TxManager, repo any, auth messagingports.UserLookup, bus ports.EventBus, clk ports.Clock) *Service {
	var stores Stores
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
	return NewService(tx, stores, auth, bus, clk)
}
