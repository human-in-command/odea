package orchestration

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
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

func newTestService(
	tx ports.TxManager,
	repo any,
	machines orchestrationports.MachineLookup,
	sessions orchestrationports.SessionStore,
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
	return orchestrationapp.NewService(tx, stores, machines, sessions, nil, bus, clk)
}

type stubTxManager struct{}

func (stubTxManager) WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

func (stubTxManager) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type stubClock struct {
	now time.Time
}

func (c stubClock) Now() time.Time { return c.now }

type recordingBus struct {
	events []ports.Event
}

func (b *recordingBus) Publish(_ context.Context, channel string, ev ports.Event) error {
	ev.Channel = channel
	b.events = append(b.events, ev)
	return nil
}

func (b *recordingBus) Subscribe(_ context.Context, _ ...string) (ports.Subscription, error) {
	return nil, nil
}

type stubSessionRepo struct {
	orchestrationports.SessionStore
	sess domain.SessionDetail
}

func (r *stubSessionRepo) GetSessionByID(_ context.Context, id int64) (domain.SessionDetail, error) {
	if id != r.sess.ID {
		return domain.SessionDetail{}, domain.ErrNotFound
	}
	return r.sess, nil
}

func wireBytes(t *testing.T, v any) string {
	t.Helper()
	rec := httptest.NewRecorder()
	httpx.WriteJSON(rec, 200, v)
	return rec.Body.String()
}

func assertSameWire(t *testing.T, name string, before, after any) {
	t.Helper()
	if b, a := wireBytes(t, before), wireBytes(t, after); b != a {
		t.Errorf("%s: JSON changed\nbefore: %s\n after: %s", name, b, a)
	}
}
