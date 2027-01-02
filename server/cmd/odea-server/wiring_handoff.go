package main

import (
	"log/slog"

	handoffapp "odea/server/internal/app/handoff"
	launchapp "odea/server/internal/app/launch"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/ports"
)

func newHandoffService(
	logger *slog.Logger,
	clk ports.Clock,
	repos repositories,
	infra stores,
	messagingSvc *messagingapp.Service,
	launchSvc *launchapp.Service,
) *handoffapp.Service {
	handoffSvc := handoffapp.NewService(repos.txMgr, handoffapp.Stores{
		HandoffInventory:   repos.orchestration,
		Handoffs:           repos.orchestration,
		HandoffReturns:     repos.orchestration,
		HandoffCore:        repos.orchestration,
		HandoffRelay:       repos.orchestration,
		HandoffContext:     repos.orchestration,
		HandoffReminders:   repos.orchestration,
		AutoHandoffQueue:   repos.orchestration,
		AutoHandoffNotices: repos.orchestration,
		HandoffWaitCauses:  repos.orchestration,
		WarmHibernate:      repos.orchestration,
		WakeWaits:          repos.orchestration,
		LaunchFallback:     repos.orchestration,
		LaunchRefusals:     repos.orchestration,
		Sleeping:           repos.orchestration,
		Launches:           repos.orchestration,
		Actions:            repos.orchestration,
		Installations:      repos.orchestration,
		ConnectorConfig:    repos.orchestration,
		ToolAccounts:       repos.orchestration,
		Quotas:             repos.orchestration,
		ConnectorTelemetry: repos.orchestration,
		Delivery:           repos.orchestration,
		DeliveryState:      repos.orchestration,
		Authz:              repos.orchestration,
	}, repos.session, messagingSvc, infra.eventBus, clk, launchSvc)
	launchSvc.SetHandoffs(handoffSvc)
	launchSvc.ToolAccounts().SetHibernatedWakeRetrier(handoffSvc)
	messagingSvc.SetHibernatedHandoffWaker(handoffSvc)
	handoffSvc.SetSecretKeys(infra.secretKeys)
	handoffSvc.SetConductRepository(repos.conduct)
	handoffSvc.SetLogger(logger)
	return handoffSvc
}
