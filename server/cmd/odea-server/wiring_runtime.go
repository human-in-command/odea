package main

import (
	"log/slog"

	handoffapp "odea/server/internal/app/handoff"
	launchapp "odea/server/internal/app/launch"
	messagingapp "odea/server/internal/app/messaging"
	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/ports"
)

func newRuntimeService(
	logger *slog.Logger,
	clk ports.Clock,
	repos repositories,
	infra stores,
	messagingSvc *messagingapp.Service,
	launchSvc *launchapp.Service,
	handoffSvc *handoffapp.Service,
) *runtimeapp.Service {
	runtimeSvc := runtimeapp.NewService(repos.txMgr, runtimeapp.Stores{
		ConnectorTelemetry:  repos.orchestration,
		ConnectorBatch:      repos.orchestration,
		Installations:       repos.orchestration,
		SpawnActions:        repos.orchestration,
		Permissions:         repos.orchestration,
		PermissionWaits:     repos.orchestration,
		PermissionLifecycle: repos.orchestration,
		Reconnect:           repos.orchestration,
		Delivery:            repos.orchestration,
		DeliveryState:       repos.orchestration,
		DeliveryParity:      repos.orchestration,
		TurnWaits:           repos.orchestration,
		Secrets:             repos.orchestration,
		Compactions:         repos.orchestration,
	}, repos.session, messagingSvc, infra.eventBus, clk, handoffSvc, launchSvc)
	runtimeSvc.SetSecretKeys(infra.secretKeys)
	runtimeSvc.SetLogger(logger)
	return runtimeSvc
}
