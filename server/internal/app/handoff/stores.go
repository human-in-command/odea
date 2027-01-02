package handoff

import (
	handoffports "odea/server/internal/ports/handoff"
)

type Stores struct {
	HandoffInventory   handoffports.HandoffInventoryRepository
	Handoffs           handoffports.HandoffLifecycleRepository
	HandoffReturns     handoffports.HandoffReturnRepository
	HandoffCore        handoffports.HandoffCoreRepository
	HandoffRelay       handoffports.HandoffRelayRepository
	HandoffContext     handoffports.HandoffContextRepository
	HandoffReminders   handoffports.HandoffReminderRepository
	AutoHandoffQueue   handoffports.AutoHandoffQueueRepository
	AutoHandoffNotices handoffports.AutoHandoffNoticeRepository
	HandoffWaitCauses  handoffports.HandoffWaitCauseRepository
	WarmHibernate      handoffports.WarmHibernateHandoffRepository
	WakeWaits          handoffports.HibernatedWakeWaitRepository
	LaunchFallback     handoffports.HandoffLaunchFallbackRepository
	LaunchRefusals     handoffports.LaunchRefusalRepository
	Sleeping           handoffports.SleepingParticipationRepository
	Launches           handoffports.LaunchRepository
	Actions            handoffports.ActionRepository
	Installations      handoffports.InstallationRepository
	ConnectorConfig    handoffports.ConnectorConfigRepository
	ToolAccounts       handoffports.ToolAccountRepository
	Quotas             handoffports.QuotaRepository
	ConnectorTelemetry handoffports.ConnectorTelemetryRepository
	Delivery           handoffports.DeliveryRepository
	DeliveryState      handoffports.DeliveryStateRepository
	Authz              handoffports.AuthzRepository
}
