package session

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	sessionports "odea/server/internal/ports/session"
)

var errUnreadTest = errors.New("read failed")

type failingUsageRepo struct {
	*pr2aStubUsageRepo
	bundleErr, cyclesErr error
}

func (r failingUsageRepo) LoadUsageWindowBundle(ctx context.Context, owner int64, since, until time.Time, step float64, maxBar int64, cache bool) (sessionports.UsageWindowBundle, error) {
	if r.bundleErr != nil {
		return sessionports.UsageWindowBundle{}, r.bundleErr
	}
	return r.pr2aStubUsageRepo.LoadUsageWindowBundle(ctx, owner, since, until, step, maxBar, cache)
}

func (r failingUsageRepo) ListOwnerAccountCycleVolumes(context.Context, int64, []sessionports.AccountCycleQuery) ([]domain.UsageCycleVolume, error) {
	return nil, r.cyclesErr
}

func failingUsageHandler(repo failingUsageRepo, now time.Time) *Handler {
	clk := ports.NewFakeClock(now)
	return NewHandler(Deps{
		Clock:    clk,
		Reads:    &httpx.ReadModel{Clock: clk},
		Sessions: sessionapp.NewService(nil, sessionapp.Stores{Usage: repo, LaunchUsage: repo, AccountUsage: repo, UsageBatch: repo}, nil, nil, "test"),
	})
}

func TestUsageRoutesReturnTheErrorOfTheSessionRead(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	rt := failingUsageHandler(failingUsageRepo{pr2aStubUsageRepo: &pr2aStubUsageRepo{}, bundleErr: errUnreadTest}, now)
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	for target, fn := range map[string]http.HandlerFunc{"/api/v3/ui/usage": rt.handleUIUsageParity, "/api/v3/usage": rt.handleUsage} {
		if rec := callRouterHandler(t, fn, op, target); rec.Code != http.StatusInternalServerError {
			t.Errorf("GET %s = %d, want 500: %s", target, rec.Code, rec.Body.String())
		}
	}
}

// The public usage route says which part is missing and keeps the closed list
// of its measure states.
func TestPublicUsageNeverSaysUnreadableAsAMeasure(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	resets := now.Add(time.Hour)
	stub := &pr2aStubUsageRepo{
		usageAccounts: []sessionports.UsageAccountRow{{ID: 3, BillingTier: "paid"}},
		quotaHistory: []domain.QuotaHistorySample{{
			ToolAccountID: 3, Window: "5h", Utilization: 40, MeasuredAt: now.Add(-time.Minute), ResetsAt: &resets,
		}},
	}
	rt := failingUsageHandler(failingUsageRepo{pr2aStubUsageRepo: stub, cyclesErr: errUnreadTest}, now)
	rec := callRouterHandler(t, rt.handleUsage, domain.Actor{Kind: domain.ActorOperator, UserID: 7}, "/api/v3/usage")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `"unread":["cycle_volumes"]`) {
		t.Fatalf("GET /api/v3/usage = %d, want cycle_volumes unread: %s", rec.Code, body)
	}
	if strings.Contains(body, "unreadable") {
		t.Fatalf("a public route served the screens' measure state: %s", body)
	}
}

type failingPulseRepo struct {
	*pulseTestSessionRepo
	openErr error
}

func (r failingPulseRepo) ListPulseOpenSessions(context.Context, []int64, int64, int64) ([]sessionports.PulseOpenSessionRow, error) {
	return r.openSessions, r.openErr
}

func TestPulseReturnsTheErrorOfTheOpenSessionsRead(t *testing.T) {
	t.Parallel()
	clk := ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	repo := failingPulseRepo{
		pulseTestSessionRepo: &pulseTestSessionRepo{agents: []sessionports.PulseAgentRow{{ID: 1, OwnerUserID: 7}}},
		openErr:              errUnreadTest,
	}
	rt := NewHandler(Deps{
		Clock:    clk,
		Reads:    &httpx.ReadModel{Clock: clk},
		Sessions: sessionapp.NewService(nil, sessionapp.Stores{Pulse: repo, Support: repo}, nil, clk, "test"),
	})
	code, _, raw := callPulseHandler(t, rt, domain.Actor{Kind: domain.ActorOperator, UserID: 7}, "/api/v3/pulse")
	if code != http.StatusInternalServerError {
		t.Fatalf("GET /api/v3/pulse = %d, want 500: %s", code, raw)
	}
}

func (r failingUsageRepo) ListOwnerKeyUsage(context.Context, int64, []int64, time.Time, time.Time) ([]domain.UsageScreenSessionInput, map[int64]bool, error) {
	return nil, nil, nil
}
