package main

import (
	"log/slog"

	contentapp "odea/server/internal/app/content"
	launchapp "odea/server/internal/app/launch"
	messagingapp "odea/server/internal/app/messaging"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/ports"
)

func newLaunchService(
	logger *slog.Logger,
	clk ports.Clock,
	repos repositories,
	st stores,
	messagingSvc *messagingapp.Service,
	contentSvc *contentapp.Service,
	toolAccountsSvc *toolaccountsapp.Service,
) *launchapp.Service {
	launchSvc := launchapp.NewService(repos.txMgr, launchapp.Stores{
		KeyCredit:           repos.keyCredit,
		ToolAccounts:        repos.orchestration,
		Quotas:              repos.orchestration,
		Installations:       repos.orchestration,
		Launches:            repos.orchestration,
		SpawnAttach:         repos.orchestration,
		LaunchApprovals:     repos.orchestration,
		Actions:             repos.orchestration,
		SpawnActions:        repos.orchestration,
		Handoffs:            repos.orchestration,
		AutoHandoffNotices:  repos.orchestration,
		WarmHibernateCancel: repos.orchestration,
		ConnectorConfig:     repos.orchestration,
		TerminationRequests: repos.orchestration,
		MajorConfirmations:  repos.orchestration,
		ToolConnections:     repos.orchestration,
		DeliveryState:       repos.orchestration,
		Authz:               repos.orchestration,
		Routing:             repos.orchestration,
		SessionMetadata:     repos.session,
		ThreadZDR:           repos.orchestration,
		Relief:              repos.orchestration,
		Seats:               repos.orchestration,
		LaunchRefusals:      repos.orchestration,
		OwnerSeats:          repos.orchestration,
		SeatReleases:        repos.orchestration,
	}, toolAccountsSvc, repos.machine, repos.session, messagingSvc, st.eventBus, clk)
	launchSvc.SetContentService(contentSvc)
	launchSvc.SetLogger(logger)
	return launchSvc
}
