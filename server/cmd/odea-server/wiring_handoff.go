package main

import (
	"log/slog"

	handoffapp "odea/server/internal/app/handoff"
	messagingapp "odea/server/internal/app/messaging"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/ports"
)

func newHandoffService(
	logger *slog.Logger,
	clk ports.Clock,
	repos repositories,
	infra stores,
	messagingSvc *messagingapp.Service,
	orchestrationSvc *orchestrationapp.Service,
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
		WarmHibernate:      repos.orchestration,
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
	}, repos.session, messagingSvc, infra.eventBus, clk, orchestrationSvc)
	orchestrationSvc.SetHandoffs(handoffSvc)
	messagingSvc.SetHibernatedHandoffWaker(handoffSvc)
	handoffSvc.SetSecretKeys(infra.secretKeys)
	handoffSvc.SetConductRepository(repos.conduct)
	handoffSvc.SetLogger(logger)
	return handoffSvc
}
