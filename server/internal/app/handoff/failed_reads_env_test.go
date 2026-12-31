package handoff

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

var errStoreDown = errors.New("store down")

var failedReadOperator = domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}

type failingReads struct {
	*lot1aOrchRepo
	fail string
}

func (r *failingReads) err(read string) error {
	if r.fail == read {
		return errStoreDown
	}
	return nil
}

func (r *failingReads) ListToolAccountsByOwner(ctx context.Context, owner int64) ([]domain.ToolAccount, error) {
	if err := r.err("accounts"); err != nil {
		return nil, err
	}
	return r.lot1aOrchRepo.ListToolAccountsByOwner(ctx, owner)
}

func (r *failingReads) ListInstallationsByMachine(ctx context.Context, machine int64) ([]domain.Installation, error) {
	if err := r.err("installations"); err != nil {
		return nil, err
	}
	if r.fail == "find installation" {
		return nil, nil
	}
	return r.lot1aOrchRepo.ListInstallationsByMachine(ctx, machine)
}

func (r *failingReads) FindInstallationByMachineAndTool(ctx context.Context, machine int64, tool string) (domain.Installation, error) {
	if err := r.err("find installation"); err != nil {
		return domain.Installation{}, err
	}
	return r.lot1aOrchRepo.FindInstallationByMachineAndTool(ctx, machine, tool)
}

func (r *failingReads) ListInventoryChoicesByMachine(ctx context.Context, machine int64) ([]domain.InventoryChoice, error) {
	if err := r.err("inventory choices"); err != nil {
		return nil, err
	}
	return r.lot1aOrchRepo.ListInventoryChoicesByMachine(ctx, machine)
}

func (r *failingReads) ListQuotasByOwner(ctx context.Context, owner int64) ([]domain.QuotaWindow, error) {
	if err := r.err("quotas"); err != nil {
		return nil, err
	}
	return r.lot1aOrchRepo.ListQuotasByOwner(ctx, owner)
}

func (r *failingReads) ListOpenSessionsForArbitration(ctx context.Context, owner int64) ([]domain.ArbitrationSession, error) {
	if err := r.err("open sessions"); err != nil {
		return nil, err
	}
	return r.lot1aOrchRepo.ListOpenSessionsForArbitration(ctx, owner)
}

func (r *failingReads) ListProviderLastLaunches(ctx context.Context, owner int64) ([]domain.ProviderLastLaunch, error) {
	if err := r.err("last launches"); err != nil {
		return nil, err
	}
	return r.lot1aOrchRepo.ListProviderLastLaunches(ctx, owner)
}

func (r *failingReads) ListUserLevelOverrides(ctx context.Context, owner int64) ([]domain.UserLevelOverride, error) {
	if err := r.err("level overrides"); err != nil {
		return nil, err
	}
	return r.lot1aOrchRepo.ListUserLevelOverrides(ctx, owner)
}

func (r *failingReads) ListUserLevelModelChoices(ctx context.Context, owner int64) ([]domain.LevelModelChoice, error) {
	if err := r.err("level choices"); err != nil {
		return nil, err
	}
	return r.lot1aOrchRepo.ListUserLevelModelChoices(ctx, owner)
}

func failedReadEnv() (*Service, *failingReads) {
	now := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
	paid, local := int64(10), int64(11)
	used := 20.0
	resets := now.Add(2 * time.Hour)
	base := &lot1aOrchRepo{
		installations: []domain.Installation{
			{ID: 1, MachineID: 10, MachineName: "devbox", Tool: "claude-code", ToolAccountID: &paid,
				Capabilities: []byte(`{"models":["claude-sonnet-5-5"]}`)},
			{ID: 2, MachineID: 10, MachineName: "devbox", Tool: "opencode", ToolAccountID: &local,
				Capabilities: []byte(`{"models":["ollama/qwen3"]}`)},
		},
		toolAccounts: []domain.ToolAccount{
			{ID: paid, OwnerUserID: 1, Provider: "anthropic", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
			{ID: local, OwnerUserID: 1, Provider: "ollama", BillingTier: domain.BillingTierLocal},
		},
		quotas: []domain.QuotaWindow{
			{ToolAccountID: paid, WindowName: "week", Utilization: &used, MeasuredAt: now, ResetsAt: &resets},
		},
	}
	repo := &failingReads{lot1aOrchRepo: base}
	stores := lot1aStores(base)
	stores.ToolAccounts, stores.Installations, stores.ConnectorConfig = repo, repo, repo
	stores.Quotas, stores.HandoffReturns = repo, repo
	launches := &stores.launches
	launches.ToolAccounts, launches.Installations, launches.ConnectorConfig = repo, repo, repo
	launches.Quotas = repo
	accounts := &stores.accounts
	accounts.ToolAccounts, accounts.Installations, accounts.ConnectorConfig = repo, repo, repo
	accounts.Quotas, accounts.LevelOverrides, accounts.Levels = repo, repo, repo
	machines := &lot1aMachineRepo{machines: map[string]domain.Machine{"devbox": {ID: 10, OwnerUserID: 1, Name: "devbox"}}}
	sessions := &lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{
		501: {
			Session:   domain.Session{ID: 501, AgentID: 11, Code: "s501q", Adapter: "claude-code", LastSeenAt: now},
			AgentName: "dev", AgentType: "claude-code", MachineID: 10, MachineName: "devbox", OwnerUserID: 1,
		},
	}}
	svc := newTestService(stubTxManager{}, stores, machines, sessions, &recordingEventBus{}, &stubClock{now: now})
	return svc, repo
}

func assertUnavailable(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, domain.ErrUnavailable) || !errors.Is(err, errStoreDown) {
		t.Fatalf("want a 503 caused by the failed read, got %v", err)
	}
}

func captureLog(svc *Service) *strings.Builder {
	out := &strings.Builder{}
	logger := slog.New(slog.NewTextHandler(out, nil))
	svc.SetLogger(logger)
	svc.launches.SetLogger(logger)
	return out
}

func retryAt(t *testing.T, svc *Service, moment time.Time) int {
	t.Helper()
	svc.clock.(*stubClock).now = moment
	settled, err := svc.launches.RetryDeferred(context.Background())
	if err != nil {
		t.Fatalf("RetryDeferred: %v", err)
	}
	return settled
}
