package httpapi

import (
	"context"

	orchestrationhttp "odea/server/internal/adapters/httpapi/orchestration"
	messagingapp "odea/server/internal/app/messaging"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	orchestrationports "odea/server/internal/ports/orchestration"
)

type testAllOrchestrationPorts interface {
	orchestrationports.ToolAccountRepository
	orchestrationports.InstallationRepository
	orchestrationports.InstallationAccountsRepository
	orchestrationports.LaunchRepository
	orchestrationports.LaunchApprovalRepository
	orchestrationports.ActionRepository
	orchestrationports.HandoffRepository
	orchestrationports.HandoffCoreRepository
	orchestrationports.HandoffContextRepository
	orchestrationports.HandoffReminderRepository
	orchestrationports.WarmHibernateHandoffRepository
	orchestrationports.ConnectorConfigRepository
	orchestrationports.ConnectorBatchRepository
	orchestrationports.PermissionRepository
	orchestrationports.PermissionWaitRepository
	orchestrationports.PermissionRequestLifecycleRepository
	orchestrationports.ReconnectRepository
	orchestrationports.MachineTokenRepository
	orchestrationports.DeliveryRepository
	orchestrationports.ConnectorDeliveryParityRepository
	orchestrationports.SecretReceiptRepository
	orchestrationports.CompactionLifecycleRepository
	orchestrationports.OrchestrationLevelRepository
	orchestrationports.LevelsPanelRepository
	orchestrationports.AuthzRepository
	orchestrationports.RoutingRepository
	orchestrationports.AccountMergeRepository
	ports.ProjectMarksRepository
	ports.ThreadZDRRepository
}

func newTestOrchestrationService(
	tx ports.TxManager,
	repo any,
	machines orchestrationports.MachineLookup,
	sessions orchestrationports.SessionStore,
	messaging *messagingapp.Service,
	bus ports.EventBus,
	clk ports.Clock,
) *orchestrationapp.Service {
	var stores orchestrationapp.Stores
	if repo != nil {
		stores.ToolAccounts, _ = repo.(orchestrationports.ToolAccountRepository)
		stores.Installations, _ = repo.(orchestrationports.InstallationRepository)
		stores.InstallAccounts, _ = repo.(orchestrationports.InstallationAccountsRepository)
		stores.Launches, _ = repo.(orchestrationports.LaunchRepository)
		stores.LaunchApprovals, _ = repo.(orchestrationports.LaunchApprovalRepository)
		stores.Actions, _ = repo.(orchestrationports.ActionRepository)
		stores.Handoffs, _ = repo.(orchestrationports.HandoffRepository)
		stores.HandoffCore, _ = repo.(orchestrationports.HandoffCoreRepository)
		stores.HandoffContext, _ = repo.(orchestrationports.HandoffContextRepository)
		stores.HandoffReminders, _ = repo.(orchestrationports.HandoffReminderRepository)
		stores.WarmHibernate, _ = repo.(orchestrationports.WarmHibernateHandoffRepository)
		stores.ConnectorConfig, _ = repo.(orchestrationports.ConnectorConfigRepository)
		stores.ConnectorBatch, _ = repo.(orchestrationports.ConnectorBatchRepository)
		stores.Permissions, _ = repo.(orchestrationports.PermissionRepository)
		stores.PermissionWaits, _ = repo.(orchestrationports.PermissionWaitRepository)
		stores.PermissionLifecycle, _ = repo.(orchestrationports.PermissionRequestLifecycleRepository)
		stores.Reconnect, _ = repo.(orchestrationports.ReconnectRepository)
		stores.MachineTokens, _ = repo.(orchestrationports.MachineTokenRepository)
		stores.Delivery, _ = repo.(orchestrationports.DeliveryRepository)
		stores.DeliveryParity, _ = repo.(orchestrationports.ConnectorDeliveryParityRepository)
		stores.Secrets, _ = repo.(orchestrationports.SecretReceiptRepository)
		stores.Compactions, _ = repo.(orchestrationports.CompactionLifecycleRepository)
		stores.Levels, _ = repo.(orchestrationports.OrchestrationLevelRepository)
		stores.LevelsPanel, _ = repo.(orchestrationports.LevelsPanelRepository)
		stores.Authz, _ = repo.(orchestrationports.AuthzRepository)
		stores.Routing, _ = repo.(orchestrationports.RoutingRepository)
		stores.AccountMerge, _ = repo.(orchestrationports.AccountMergeRepository)
		stores.ProjectMarks, _ = repo.(ports.ProjectMarksRepository)
		stores.ThreadZDR, _ = repo.(ports.ThreadZDRRepository)
	}
	return orchestrationapp.NewService(tx, stores, machines, sessions, messaging, bus, clk)
}

func (rt *Router) registerTestOrchestrationRoutes() *orchestrationhttp.Handler {
	rt.orchestrationHandler = orchestrationhttp.Register(rt.mux, orchestrationhttp.Deps{
		Clock:   rt.deps.Clock,
		Logger:  rt.deps.Logger,
		DBReady: rt.deps.DBReady,

		Orchestration: rt.deps.Orchestration,
		Reads:         rt.reads(),

		VerifyThreadLaunchAccess:       rt.verifyThreadLaunchAccess,
		RecordRepoApprovalRefusal:      rt.recordRepoApprovalRefusal,
		IsNewcomerGuideActive:          rt.isNewcomerGuideActive,
		LoadSessionSpaces:              rt.loadSessionSpaces,
		PublishSessionTeamUIEventAsync: rt.publishSessionTeamUIEventAsync,
		PublishedPublicKey:             rt.publishedPublicKey,
		ServedVersionForMachine:        rt.servedVersionForMachine,
	})
	return rt.orchestrationHandler
}

var _ = func(ctx context.Context, actor domain.Actor) {}
