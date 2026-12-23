package worker

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
)

const (
	creditAccountA   = int64(10)
	creditAccountB   = int64(11)
	creditAccountZai = int64(3)
)

// twoAccountScenario is one tool that runs two accounts of one provider at once, both
// serving the model of two sessions: 100 on account A and 101 on account B. Both
// accounts have room.
func twoAccountScenario(now time.Time) (*failoverStubWorkerRepo, *failoverStubEphemeral) {
	repo, eph := failoverScenario(now)
	a, b := creditAccountA, creditAccountB
	repo.choices = map[int64][]domain.InventoryChoice{5: nonZDRRepoChoices(5, "/srv/repo")}
	repo.accounts[1] = []domain.ToolAccount{
		{ID: a, OwnerUserID: 1, Provider: "openrouter", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree, Key: "or-a", AutoPick: true},
		{ID: b, OwnerUserID: 1, Provider: "openrouter", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree, Key: "or-b", AutoPick: true},
		{ID: creditAccountZai, OwnerUserID: 1, Provider: "zai", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid, Key: "z1"},
	}
	models := []byte(`["` + domain.OpenRouterFreeRouter + `"]`)
	repo.installations[1] = []domain.Installation{{
		ID: 11, MachineID: 5, Tool: "opencode", ToolAccountID: &a,
		Capabilities: json.RawMessage(`{"state":"confirmed","parallel_accounts":true,"repositories":[{"name":"repo","path":"/srv/repo"}],"models":["` + domain.OpenRouterFreeRouter + `"]}`),
		Accounts: []domain.InstallationAccount{
			{InstallationID: 11, ToolAccountID: a, Models: models},
			{InstallationID: 11, ToolAccountID: b, Models: models},
		},
	}}
	repo.quotas[1] = []domain.QuotaWindow{usedWindow(a, 10, now), usedWindow(b, 10, now), usedWindow(creditAccountZai, 10, now)}

	onA := repo.creditSess[1][0]
	onA.Adapter, onA.AgentType, onA.Model, onA.CWD = "opencode", "opencode", domain.OpenRouterFreeRouter, "/srv/repo"
	onB := onA
	onA.ToolAccountID, onB.ToolAccountID = &a, &b
	onB.SessionID, onB.AgentID, onB.Code = 101, 11, "w101"
	repo.creditSess[1] = []workerports.CreditSession{onA, onB}
	eph.presences[101] = ports.SessionPresence{SessionID: 101, InTurn: eph.presences[100].InTurn}
	return repo, eph
}

// withZai adds another tool, on a subscription of another provider with room.
func withZai(repo *failoverStubWorkerRepo) {
	zai := creditAccountZai
	repo.installations[1] = append(repo.installations[1], domain.Installation{
		ID: 12, MachineID: 5, Tool: "zcode", ToolAccountID: &zai,
		Capabilities: json.RawMessage(`{"state":"confirmed","repositories":[{"name":"repo","path":"/srv/repo"}],"models":["glm-5.3-flash"]}`),
	})
}

func usedWindow(account int64, used float64, now time.Time) domain.QuotaWindow {
	return domain.QuotaWindow{ToolAccountID: account, WindowName: "5h", Utilization: &used, MeasuredAt: now}
}

func setUsed(repo *failoverStubWorkerRepo, account int64, used float64) {
	for i := range repo.quotas[1] {
		if repo.quotas[1][i].ToolAccountID == account {
			repo.quotas[1][i].Utilization = &used
		}
	}
}

func runCreditTick(t *testing.T, repo *failoverStubWorkerRepo, eph *failoverStubEphemeral, bus ports.EventBus, now time.Time) {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := newTestService(failoverStubTx{}, repo.stores(), bus, eph, &failoverStubClock{now: now}, logger, DefaultConfig())
	if _, err := svc.RunCreditFailoverTick(context.Background()); err != nil {
		t.Fatalf("RunCreditFailoverTick: %v", err)
	}
}

// When nothing says which of two accounts the sessions run on, the provider is
// judged as a whole: either account stops both sessions, and neither is a target.
func TestCreditFailoverUnknownAccountIsJudgedByProvider(t *testing.T) {
	now := time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC)
	since := now.Add(-time.Hour)
	failures := func(repo *failoverStubWorkerRepo) {
		for i := 1; i <= domain.LaunchFailureThreshold; i++ {
			repo.launchOutcomes[1] = append(repo.launchOutcomes[1], domain.ProviderLaunchOutcome{
				Provider: "openrouter", FinishedAt: now.Add(-time.Duration(i) * time.Minute),
			})
		}
	}
	for _, tc := range []struct {
		name   string
		mutate func(*failoverStubWorkerRepo)
		moves  bool
	}{
		{"both have room", func(*failoverStubWorkerRepo) {}, false},
		{"A exhausted", func(r *failoverStubWorkerRepo) { setUsed(r, creditAccountA, 100) }, true},
		{"B exhausted", func(r *failoverStubWorkerRepo) { setUsed(r, creditAccountB, 100) }, true},
		{"provider suspended", func(r *failoverStubWorkerRepo) {
			for i := range r.accounts[1][:2] {
				r.accounts[1][i].Suspended, r.accounts[1][i].SwitchesSessionsSince = true, &since
			}
		}, true},
		{"launches fail", failures, true},
		{"launches fail, then one succeeds", func(r *failoverStubWorkerRepo) {
			failures(r)
			r.launchOutcomes[1] = append(r.launchOutcomes[1], domain.ProviderLaunchOutcome{Provider: "openrouter", Succeeded: true, FinishedAt: now})
		}, false},
		{"exhausted, one account kept for manual use", func(r *failoverStubWorkerRepo) {
			setUsed(r, creditAccountA, 100)
			r.accounts[1][1].ManualOnly = true
		}, false},
	} {
		for _, elsewhere := range []bool{true, false} {
			name := tc.name + ", nowhere else to go"
			if elsewhere {
				name = tc.name + ", another subscription has room"
			}
			t.Run(name, func(t *testing.T) {
				repo, eph := twoAccountScenario(now)
				repo.launchOutcomes = make(map[int64][]domain.ProviderLaunchOutcome)
				if elsewhere {
					withZai(repo)
				}
				for i := range repo.creditSess[1] {
					repo.creditSess[1][i].ToolAccountID = nil
				}
				tc.mutate(repo)
				runCreditTick(t, repo, eph, nil, now)
				if want := tc.moves && elsewhere; (len(repo.actions) > 0) != want {
					t.Fatalf("switches = %d, want some: %v", len(repo.actions), want)
				}
				for _, a := range repo.actions {
					if a.TargetToolAccountID == nil || *a.TargetToolAccountID != creditAccountZai {
						t.Fatalf("target account = %v, want the other provider's %d", a.TargetToolAccountID, creditAccountZai)
					}
				}
			})
		}
	}
}

// The reset of one account wakes a session of unknown account only when nothing of
// its provider is exhausted any more.
func TestCreditResetWakeUnknownAccountIsJudgedByProvider(t *testing.T) {
	now := time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name  string
		usedB float64
		want  int
	}{{"B has room", 10, 1}, {"B exhausted", 100, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			repo, eph := twoAccountScenario(now)
			repo.autoSwitch[1] = false
			repo.creditSess[1] = repo.creditSess[1][:1]
			repo.creditSess[1][0].ToolAccountID = nil
			resetAccountA(repo, now)
			setUsed(repo, creditAccountB, tc.usedB)
			bus := &failoverStubBus{}
			runCreditTick(t, repo, eph, bus, now)
			if got := resumedEvents(bus); got != tc.want {
				t.Fatalf("wake events = %d, want %d", got, tc.want)
			}
		})
	}
}

func resumedEvents(bus *failoverStubBus) int {
	n := 0
	for _, ev := range bus.events {
		if ev.Type == "credit.resumed" {
			n++
		}
	}
	return n
}

// resetAccountA leaves account A with an exhausted window that reset a minute ago.
func resetAccountA(repo *failoverStubWorkerRepo, now time.Time) {
	resetAt := now.Add(-time.Minute)
	setUsed(repo, creditAccountA, 100)
	repo.quotas[1][0].ResetsAt, repo.quotas[1][0].MeasuredAt = &resetAt, now.Add(-10*time.Minute)
}
