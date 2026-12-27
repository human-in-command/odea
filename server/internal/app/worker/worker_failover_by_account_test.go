package worker

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
)

// Two accounts of one provider are two subscriptions: what stops account A moves its
// session to account B, and leaves the session of B where it is.
func TestCreditFailoverIsJudgedByAccount(t *testing.T) {
	now := time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC)
	since := now.Add(-time.Hour)
	failing := func(r *failoverStubWorkerRepo, account int64) {
		if r.launchOutcomes == nil {
			r.launchOutcomes = make(map[int64][]domain.ProviderLaunchOutcome)
		}
		for i := 1; i <= domain.LaunchFailureThreshold; i++ {
			r.launchOutcomes[1] = append(r.launchOutcomes[1], domain.ProviderLaunchOutcome{
				Provider: "openrouter", AccountID: account, FinishedAt: now.Add(-time.Duration(i) * time.Minute),
			})
		}
	}
	exhausted := func(r *failoverStubWorkerRepo) { setUsed(r, creditAccountA, 100) }
	for _, tc := range []struct {
		name   string
		mutate func(*failoverStubWorkerRepo)
		want   int64 // account the session of A moves to, 0: it stays
	}{
		{"exhausted", exhausted, creditAccountB},
		{"free account paused", func(r *failoverStubWorkerRepo) {
			r.quotas[1] = r.quotas[1][1:]
			r.accounts[1][0].Capabilities = domain.WriteAccountBackoff(nil, "", &domain.AccountBackoff{N: 1, Until: now.Add(time.Hour), Reason: "usage limit reached"})
		}, creditAccountB},
		{"suspended", func(r *failoverStubWorkerRepo) {
			r.accounts[1][0].Suspended, r.accounts[1][0].SwitchesSessionsSince = true, &since
			r.accounts[1][1].Resumed = true
		}, creditAccountB},
		{"launches fail", func(r *failoverStubWorkerRepo) { failing(r, creditAccountA) }, creditAccountB},
		{"launches fail while B's succeed", func(r *failoverStubWorkerRepo) {
			failing(r, creditAccountA)
			r.launchOutcomes[1] = append(r.launchOutcomes[1], domain.ProviderLaunchOutcome{Provider: "openrouter", AccountID: creditAccountB, Succeeded: true, FinishedAt: now})
		}, creditAccountB},
		{"exhausted, B kept for manual use", func(r *failoverStubWorkerRepo) {
			exhausted(r)
			r.accounts[1][1].ManualOnly = true
		}, 0},
		{"exhausted, B suspended", func(r *failoverStubWorkerRepo) {
			exhausted(r)
			r.accounts[1][0].Resumed = true
			r.accounts[1][1].Suspended = true
		}, 0},
		{"exhausted, launches fail on B", func(r *failoverStubWorkerRepo) {
			exhausted(r)
			failing(r, creditAccountB)
			r.creditSess[1] = r.creditSess[1][:1]
		}, 0},
		{"exhausted, B too full to receive it", func(r *failoverStubWorkerRepo) {
			exhausted(r)
			setUsed(r, creditAccountB, 90)
		}, 0},
		{"both exhausted", func(r *failoverStubWorkerRepo) {
			exhausted(r)
			setUsed(r, creditAccountB, 100)
		}, 0},
		{"both free accounts paused", func(r *failoverStubWorkerRepo) {
			for i := range r.accounts[1][:2] {
				r.accounts[1][i].Capabilities = domain.WriteAccountBackoff(nil, "", &domain.AccountBackoff{N: 1, Until: now.Add(time.Hour), Reason: "usage limit reached"})
			}
		}, 0},
		{"A kept for manual use says nothing", func(r *failoverStubWorkerRepo) {
			exhausted(r)
			r.accounts[1][0].ManualOnly = true
		}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, eph := twoAccountScenario(now)
			tc.mutate(repo)
			runCreditTick(t, repo, eph, nil, now)
			if tc.want == 0 {
				if len(repo.actions) != 0 {
					t.Fatalf("switches = %d, want none", len(repo.actions))
				}
				return
			}
			if len(repo.handoffs) != 1 || len(repo.actions) != 1 || repo.handoffs[0].SessionID != 100 {
				t.Fatalf("%d handoffs, want the session of A alone", len(repo.handoffs))
			}
			if got := repo.actions[0].TargetToolAccountID; got == nil || *got != tc.want {
				t.Fatalf("target account = %v, want %d", got, tc.want)
			}
		})
	}
}

// A second account of the provider keeps its own rank: a paid one does not pass
// ahead of a free subscription of another provider.
func TestCreditFailoverKeepsTheTierOrder(t *testing.T) {
	now := time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name         string
		tierB, tierZ domain.BillingTier
		want         int64
	}{
		{"free sibling, paid other", domain.BillingTierFree, domain.BillingTierPaid, creditAccountB},
		{"paid sibling, free other", domain.BillingTierPaid, domain.BillingTierFree, creditAccountZai},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, eph := twoAccountScenario(now)
			withZai(repo)
			repo.accounts[1][1].BillingTier = tc.tierB
			repo.accounts[1][2].BillingTier, repo.accounts[1][2].AutoPick = tc.tierZ, true
			setUsed(repo, creditAccountA, 100)
			runCreditTick(t, repo, eph, nil, now)
			if len(repo.actions) != 1 || repo.actions[0].TargetToolAccountID == nil || *repo.actions[0].TargetToolAccountID != tc.want {
				t.Fatalf("%d switches, want one to account %d", len(repo.actions), tc.want)
			}
		})
	}
}

// The account recorded on a session is the one it started on. After the tool was
// connected to B, the exhaustion of A no longer moves it.
func TestCreditFailoverIgnoresAStaleSessionAccount(t *testing.T) {
	now := time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC)
	repo, eph := twoAccountScenario(now)
	withZai(repo)
	repo.installations[1][0].Accounts = repo.installations[1][0].Accounts[1:]
	setUsed(repo, creditAccountA, 100)
	runCreditTick(t, repo, eph, nil, now)
	if len(repo.actions) != 0 {
		t.Fatalf("switches = %d, want none: both sessions now run on B", len(repo.actions))
	}
}

// A stated reset makes only the sessions of its own account wait.
func TestTurnCutWaitsForTheResetOfItsOwnAccount(t *testing.T) {
	now := time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC)
	repo, eph := twoAccountScenario(now)
	withZai(repo)
	cutAt, resetsAt := now.Add(-2*time.Minute), now.Add(5*time.Minute)
	for i := range repo.creditSess[1] {
		s := &repo.creditSess[1][i]
		s.TurnCutAt, s.WorkThreadIDs = &cutAt, []int64{42}
		s.WaitingSince, s.WaitingThreadIDs = nil, nil
	}
	setUsed(repo, creditAccountA, 100)
	repo.quotas[1][0].ResetsAt = &resetsAt
	repo.quotas[1][0].Source, repo.quotas[1][0].Reliability = domain.QuotaSourceOutOfCredit, domain.QuotaReliabilityOfficial
	runCreditTick(t, repo, eph, nil, now)
	if repo.creditSess[1][0].TurnWaitUntil == nil || repo.creditSess[1][1].TurnWaitUntil != nil {
		t.Fatalf("waits: A until %v, B until %v, want A alone", repo.creditSess[1][0].TurnWaitUntil, repo.creditSess[1][1].TurnWaitUntil)
	}
	if len(repo.handoffs) != 1 || repo.handoffs[0].SessionID != 101 {
		t.Fatalf("%d handoffs, want the session of B alone", len(repo.handoffs))
	}
}

// The reset of an account wakes its sessions even while another account of the
// provider is exhausted.
func TestCreditResetWakesTheSessionsOfItsAccount(t *testing.T) {
	now := time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		session int
		want    int
	}{{"session of A", 0, 1}, {"session of B", 1, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			repo, eph := twoAccountScenario(now)
			repo.autoSwitch[1] = false
			repo.creditSess[1] = repo.creditSess[1][tc.session : tc.session+1]
			resetAccountA(repo, now)
			setUsed(repo, creditAccountB, 100)
			bus := &failoverStubBus{}
			runCreditTick(t, repo, eph, bus, now)
			if got := resumedEvents(bus); got != tc.want {
				t.Fatalf("wake events = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestCreditFailoverSameAccountCrossScope(t *testing.T) {
	now := time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC)
	googID := int64(20)

	setup := func(switchedLineage bool, left []domain.LeftAccount) (*failoverStubWorkerRepo, *failoverStubEphemeral) {
		repo, eph := failoverScenario(now)
		repo.creditSess[1][0].Adapter = "gemini"
		repo.creditSess[1][0].AgentType = "gemini"
		repo.creditSess[1][0].Model = "claude-opus-5-5"
		repo.creditSess[1][0].Reasoning = "high"
		repo.creditSess[1][0].ToolAccountID = &googID
		repo.creditSess[1][0].CreditSwitchedLineage = switchedLineage
		repo.left = left
		full, healthy := 100.0, 10.0
		repo.accounts[1] = []domain.ToolAccount{
			{ID: googID, OwnerUserID: 1, Provider: "google", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid, Key: "g1"},
		}
		repo.quotas[1] = []domain.QuotaWindow{
			{ToolAccountID: googID, WindowName: "5h", Scope: "claude-gpt", Utilization: &full, MeasuredAt: now},
			{ToolAccountID: googID, WindowName: "5h", Scope: "gemini", Utilization: &healthy, MeasuredAt: now},
		}
		repo.installations[1] = []domain.Installation{
			{
				ID:            10,
				MachineID:     5,
				Tool:          "gemini",
				ToolAccountID: &googID,
				Capabilities:  json.RawMessage(`{"state":"confirmed"}`),
			},
		}
		return repo, eph
	}

	t.Run("same-account single-installation cross-scope failover", func(t *testing.T) {
		repo, eph := setup(false, nil)
		runCreditTick(t, repo, eph, nil, now)
		if len(repo.actions) != 1 {
			t.Fatalf("switches = %d, want 1", len(repo.actions))
		}
		var params map[string]any
		if err := json.Unmarshal(repo.actions[0].Parameters, &params); err != nil {
			t.Fatalf("unmarshal params: %v", err)
		}
		if params["tool"] != "gemini" || params["model"] != "gemini-4-neon-xhigh" {
			t.Fatalf("picked %v/%v, want gemini/gemini-4-neon-xhigh", params["tool"], params["model"])
		}
		if got := repo.actions[0].TargetToolAccountID; got == nil || *got != googID {
			t.Fatalf("TargetToolAccountID = %v, want %d", got, googID)
		}
	})

	t.Run("lineage that left claude-gpt scope keeps healthy gemini scope on same account", func(t *testing.T) {
		left := []domain.LeftAccount{{
			AccountID: googID,
			LeftAt:    now.Add(-time.Hour),
			Model:     "claude-opus-5-5",
			Tool:      "gemini",
			Provider:  "google",
		}}
		repo, eph := setup(true, left)
		runCreditTick(t, repo, eph, nil, now)
		if len(repo.actions) != 1 {
			t.Fatalf("switches = %d, want 1", len(repo.actions))
		}
		var params map[string]any
		if err := json.Unmarshal(repo.actions[0].Parameters, &params); err != nil {
			t.Fatalf("unmarshal params: %v", err)
		}
		if params["tool"] != "gemini" || params["model"] != "gemini-4-neon-xhigh" {
			t.Fatalf("picked %v/%v, want gemini/gemini-4-neon-xhigh", params["tool"], params["model"])
		}
	})
}
