package launch

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
)

func readingOf(key string, quotas ...toolaccounts.ConnectorToolAccountQuotaInput) []toolaccounts.ConnectorToolAccountInput {
	return []toolaccounts.ConnectorToolAccountInput{{Provider: "openrouter", Label: key, Identifier: key, Quotas: quotas}}
}

func assertBlocked(t *testing.T, repo *refusalRepo, at time.Time, a, b bool) {
	t.Helper()
	got := repo.blocked(at)
	if got[refusalAccountA] != a || got[refusalAccountB] != b {
		t.Fatalf("blocked = %v, want A %v and B %v", got, a, b)
	}
}

// A later reading of one account clears its own copy, whatever scope or window it
// names, and leaves the other account's alone. A declaration without a share says
// nothing of the credit: it keeps the refusal and its mark.
func TestOwnReadingClearsASharedRefusal(t *testing.T) {
	for _, tier := range []domain.BillingTier{domain.BillingTierPaid, domain.BillingTierFree} {
		t.Run(string(tier), func(t *testing.T) {
			svc, repo := refusalEnv(oneToolTwoAccounts, tier)
			received := svc.clock.Now()
			if err := report(t, svc, OutOfCreditInput{Provider: "openrouter", Window: "5h", Detail: "usage limit reached"}); err != nil {
				t.Fatal(err)
			}
			put := func(at time.Time, items []toolaccounts.ConnectorToolAccountInput) {
				t.Helper()
				svc.clock.(*stubClock).now = at
				if _, err := svc.accounts.PutConnectorToolAccounts(context.Background(), reportingMachine, items); err != nil {
					t.Fatal(err)
				}
			}
			put(received.Add(time.Minute), readingOf("openrouter:a"))
			if len(domain.ReadSharedRefusals(repo.account(refusalAccountA).Capabilities)) != 1 {
				t.Fatalf("the declaration lost the mark: %s", repo.account(refusalAccountA).Capabilities)
			}
			assertBlocked(t, repo, received.Add(time.Minute), true, true)

			used := 30.0
			put(received.Add(2*time.Minute), readingOf("openrouter:a", toolaccounts.ConnectorToolAccountQuotaInput{Scope: "other", Window: "week", Utilization: &used}))
			assertBlocked(t, repo, received.Add(2*time.Minute), false, true)
			if left := domain.ReadSharedRefusals(repo.account(refusalAccountA).Capabilities); len(left) != 0 {
				t.Fatalf("mark left on the account that was read: %+v", left)
			}
		})
	}
}

// Nothing written for a refusal that may be another account's enters a history.
func TestSharedRefusalIsWrittenAsUnattributed(t *testing.T) {
	for machine, want := range map[refusalMachine]bool{oneToolTwoAccounts: true, twoToolsTwoAccounts: true, oneToolOneAccount: false} {
		svc, repo := refusalEnv(machine, domain.BillingTierPaid)
		if err := report(t, svc, OutOfCreditInput{Provider: "openrouter"}); err != nil {
			t.Fatal(err)
		}
		for _, w := range repo.quotas {
			if w.Unattributed != want {
				t.Errorf("%s: window of account %d unattributed = %v, want %v", machine, w.ToolAccountID, w.Unattributed, want)
			}
		}
	}
}

// A late report is judged account by account.
func TestLateSharedReportSparesTheAccountReadSince(t *testing.T) {
	svc, repo := refusalEnv(oneToolTwoAccounts, domain.BillingTierPaid)
	received := svc.clock.Now()
	used := 20.0
	repo.quotas = []domain.QuotaWindow{{ToolAccountID: refusalAccountA, WindowName: "week", Utilization: &used, MeasuredAt: received.Add(time.Second)}}
	svc.deferRetry("report", deferredEntry{failedAt: received, report: &pendingReport{
		successLog: successLog{ownerUserID: 1}, actor: reportingMachine, in: OutOfCreditInput{Provider: "openrouter", Window: "5h"},
	}})
	retryAt(t, svc, received.Add(time.Minute))
	assertBlocked(t, repo, received.Add(time.Minute), false, true)
}

func unnamedLaunch(state string) domain.Action {
	inst := int64(1)
	return domain.Action{ID: 70, Type: domain.ActionTypeSessionSpawn, State: state, TargetInstallationID: &inst,
		Parameters: json.RawMessage(`{"tool":"opencode"}`)}
}

func pausedAccounts(repo *refusalRepo, now time.Time) [2]bool {
	paused := func(id int64) bool {
		return domain.ActiveAccountBackoff(repo.account(id).Capabilities, nil, now) != nil
	}
	return [2]bool{paused(refusalAccountA), paused(refusalAccountB)}
}

// A failed launch or turn follows the same rule for the pause of a free account, and
// so does the success that ends it.
func TestFailureWithoutAccountPausesEveryPossibleOne(t *testing.T) {
	ctx, a := context.Background(), refusalAccountA
	b := refusalAccountB
	succeed := func(target *int64) func(*Service) {
		return func(s *Service) {
			act := unnamedLaunch(domain.ActionStateDone)
			act.TargetToolAccountID = target
			s.updateFreeAccountBackoffAfterAction(ctx, reportingMachine, act, ActionResultInput{}, nil, s.clock.Now())
		}
	}
	read := func(s *Service) {
		used := 30.0
		s.clock.(*stubClock).now = s.clock.Now().Add(time.Second)
		_, _ = s.accounts.PutConnectorToolAccounts(ctx, reportingMachine, readingOf("openrouter:a", toolaccounts.ConnectorToolAccountQuotaInput{Window: "week", Utilization: &used}))
	}
	for _, tc := range []struct {
		name, cause string
		sess        *domain.SessionDetail
		then        func(*Service)
		want        [2]bool
	}{
		{name: "unknown account", cause: "quota exceeded", want: [2]bool{true, true}},
		{name: "known session", cause: "quota exceeded", want: [2]bool{false, true},
			sess: &domain.SessionDetail{Session: domain.Session{ID: 601, Adapter: "opencode", ToolAccountID: &b}, MachineID: 10}},
		{name: "a success on A lifts A", cause: "quota exceeded", then: succeed(&a), want: [2]bool{false, true}},
		{name: "a success on no known account lifts both", cause: "quota exceeded", then: succeed(nil), want: [2]bool{false, false}},
		{name: "a reading of A lifts A", cause: "quota exceeded", then: read, want: [2]bool{false, true}},
		{name: "a reading does not end an outage", cause: "HTTP 503", then: read, want: [2]bool{true, true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo := refusalEnv(oneToolTwoAccounts, domain.BillingTierFree)
			now := svc.clock.Now()
			svc.recordFreeAccountFailureBackoff(ctx, 1, 10, unnamedLaunch(domain.ActionStateFailed), tc.sess, tc.cause, nil, now)
			if tc.then != nil {
				tc.then(svc)
			}
			if got := pausedAccounts(repo, now.Add(time.Minute)); got != tc.want {
				t.Fatalf("paused A, B = %v, want %v", got, tc.want)
			}
		})
	}

	t.Run("a success on no known account leaves a pause that names its account", func(t *testing.T) {
		svc, repo := refusalEnv(oneToolTwoAccounts, domain.BillingTierFree)
		act := unnamedLaunch(domain.ActionStateFailed)
		act.TargetToolAccountID = &a
		svc.recordFreeAccountFailureBackoff(ctx, 1, 10, act, nil, "quota exceeded", nil, svc.clock.Now())
		succeed(nil)(svc)
		if got := pausedAccounts(repo, svc.clock.Now()); got != [2]bool{true, false} {
			t.Fatalf("paused A, B = %v", got)
		}
	})
}
