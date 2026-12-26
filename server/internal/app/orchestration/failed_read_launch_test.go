package orchestration

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
)

var errStoreDown = errors.New("store down")

// failingReads is lot1aOrchRepo with one read made to fail, named by fail.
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

func (r *failingReads) GetSuccessorRecentReturn(ctx context.Context, session int64) (domain.SuccessorRecentReturn, error) {
	if err := r.err("recent return"); err != nil {
		return domain.SuccessorRecentReturn{}, err
	}
	return r.lot1aOrchRepo.GetSuccessorRecentReturn(ctx, session)
}

// failedReadEnv: one machine, a paid subscription and a local one (so that the
// open sessions are read), and a live session on the paid one.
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
	stores.Quotas, stores.LevelOverrides, stores.Levels, stores.HandoffReturns = repo, repo, repo, repo
	machines := &lot1aMachineRepo{machines: map[string]domain.Machine{"devbox": {ID: 10, OwnerUserID: 1, Name: "devbox"}}}
	sessions := &lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{
		501: {
			Session:   domain.Session{ID: 501, AgentID: 11, Code: "s501q", Adapter: "claude-code", LastSeenAt: now},
			AgentName: "dev", AgentType: "claude-code", MachineID: 10, MachineName: "devbox", OwnerUserID: 1,
		},
	}}
	svc := NewService(stubTxManager{}, stores, machines, sessions, nil, &recordingEventBus{}, &stubClock{now: now})
	return svc, repo
}

var failedReadOperator = domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}

func assertUnavailable(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, domain.ErrUnavailable) || !errors.Is(err, errStoreDown) {
		t.Fatalf("want a 503 caused by the failed read, got %v", err)
	}
}

// #1728: a failed read is not "no": nothing is launched.
func TestLaunchStopsOnAFailedRead(t *testing.T) {
	explicit := LaunchSessionInput{Machine: "devbox", Tool: "claude-code", Model: "claude-sonnet-5-5", Role: "Worker"}
	automatic := LaunchSessionInput{Machine: "devbox", Level: "standard", Role: "Worker"}
	for _, tc := range []struct {
		name string
		in   LaunchSessionInput
		read string
	}{
		{"explicit: installations", explicit, "installations"},
		{"explicit: inventory choices", explicit, "inventory choices"},
		{"explicit: accounts", explicit, "accounts"},
		{"explicit: quotas of the exhaustion guard", explicit, "quotas"},
		{"explicit: level overrides of the max guard", explicit, "level overrides"},
		{"explicit: level model choices", explicit, "level choices"},
		{"automatic: quotas", automatic, "quotas"},
		{"automatic: open sessions", automatic, "open sessions"},
		{"automatic: last launches", automatic, "last launches"},
		{"automatic: level overrides", automatic, "level overrides"},
		{"automatic: level model choices", automatic, "level choices"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo := failedReadEnv()
			repo.fail = tc.read
			_, err := svc.LaunchSession(context.Background(), failedReadOperator, tc.in)
			assertUnavailable(t, err)
			if len(repo.createdActions) != 0 {
				t.Fatalf("launched despite the failed read: %+v", repo.createdActions)
			}
			repo.fail = ""
			if _, err := svc.LaunchSession(context.Background(), failedReadOperator, tc.in); err != nil {
				t.Fatalf("the same launch once the store answers: %v", err)
			}
		})
	}
}
