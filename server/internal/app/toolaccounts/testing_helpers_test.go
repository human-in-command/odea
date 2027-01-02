package toolaccounts

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
)

func lot1aStores(repo *lot1aOrchRepo) Stores {
	if repo == nil {
		return Stores{}
	}
	return Stores{
		ToolAccounts:     repo,
		Quotas:           repo,
		Installations:    repo,
		InstallAccounts:  repo,
		MachineAccess:    repo,
		Launches:         repo,
		Actions:          repo,
		ConnectorConfig:  repo,
		InventoryChoices: repo,
		ToolConnections:  repo,
		LevelOverrides:   repo,
		Levels:           repo,
		LevelsPanel:      repo,
		ProjectMarks:     repo,
	}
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

func (c *stubClock) Now() time.Time { return c.now }

type recordingEventBus struct {
	events []ports.Event
}

func (b *recordingEventBus) Publish(_ context.Context, channel string, ev ports.Event) error {
	ev.Channel = channel
	b.events = append(b.events, ev)
	return nil
}

func (b *recordingEventBus) Subscribe(_ context.Context, _ ...string) (ports.Subscription, error) {
	return nil, nil
}

var (
	_ toolaccountsports.LevelsPanelRepository          = (*lot1aOrchRepo)(nil)
	_ ports.ThreadZDRRepository                        = (*lot1aOrchRepo)(nil)
	_ toolaccountsports.LevelOverrideRepository        = (*lot1aOrchRepo)(nil)
	_ toolaccountsports.OrchestrationLevelRepository   = (*lot1aOrchRepo)(nil)
	_ toolaccountsports.InstallationAccountsRepository = (*lot1aOrchRepo)(nil)
	_ ports.ProjectMarksRepository                     = (*lot1aOrchRepo)(nil)
)

func (r *lot1aOrchRepo) ListQuotaHistorySince(context.Context, int64, time.Time) ([]domain.QuotaWindow, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListRecentLaunches(context.Context, int64, int) ([]domain.LevelsPanelLaunch, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListRecentHandoffs(context.Context, int64, int) ([]domain.LevelsPanelHandoff, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListOpenSessionModels(context.Context, int64) ([]domain.LevelsPanelSession, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListHiddenNewerModels(context.Context, int64) ([]domain.HiddenNewerModel, error) {
	return r.hidden, nil
}

func (r *lot1aOrchRepo) HideNewerModel(_ context.Context, _ int64, hidden domain.HiddenNewerModel, _ time.Time) error {
	r.hidden = append(r.hidden, hidden)
	return nil
}

func (r *lot1aOrchRepo) LoadThreadZDR(context.Context, int64, ports.ThreadZDRScope) (*domain.ThreadZDR, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListUserLevelOverrides(context.Context, int64) ([]domain.UserLevelOverride, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListUserLevelOverridesByOwners(context.Context, []int64) (map[int64][]domain.UserLevelOverride, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListUserLevelModelChoices(context.Context, int64) ([]domain.LevelModelChoice, error) {
	return r.levelChoices, nil
}

func (r *lot1aOrchRepo) ListUserLevelModelChoicesByOwners(context.Context, []int64) (map[int64][]domain.LevelModelChoice, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) DeleteUserLevelOverrides(context.Context, int64, [][3]string) error {
	return nil
}

func (r *lot1aOrchRepo) RecordArbitrationDecision(context.Context, domain.ArbitrationAuditEntry) error {
	return nil
}

func (r *lot1aOrchRepo) UpsertInstallationAccount(context.Context, domain.InstallationAccount) error {
	return nil
}

func (r *lot1aOrchRepo) SyncInstallationAccounts(context.Context, int64, []domain.InstallationAccount) error {
	return nil
}

func (r *lot1aOrchRepo) ListInstallationAccountsByInstallationIDs(context.Context, []int64) (map[int64][]domain.InstallationAccount, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListOpenSessionsForArbitration(context.Context, int64) ([]domain.ArbitrationSession, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) CountOpenSessionsByAccount(context.Context, int64) (map[int64]int, error) {
	return map[int64]int{}, nil
}

func (r *lot1aOrchRepo) UpsertToolAccount(_ context.Context, acc domain.ToolAccount) (domain.ToolAccount, error) {
	return acc, nil
}

func (r *lot1aOrchRepo) LoadMarkedProjects(context.Context, int64) (*domain.ProjectIndex, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) LoadSessionProjectInput(context.Context, int64) (domain.SessionProjectInput, error) {
	return domain.SessionProjectInput{}, nil
}

func (r *lot1aOrchRepo) ListProviderLastLaunches(context.Context, int64) ([]domain.ProviderLastLaunch, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) LoadOwnerToolAccountData(context.Context, int64) (toolaccountsports.OwnerToolAccountData, error) {
	return toolaccountsports.OwnerToolAccountData{}, nil
}
