package launch

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

// #2054: a failed read picks no account, and the report is kept.

func (r *failingReads) GetMachineOwnership(ctx context.Context, machineID int64) (int64, bool, error) {
	if err := r.err("machine"); err != nil {
		return 0, false, err
	}
	if r.fail == "unknown machine" {
		return 0, false, domain.ErrNotFound
	}
	return r.lot1aOrchRepo.GetMachineOwnership(ctx, machineID)
}

func (r *failingReads) UpsertQuota(_ context.Context, _ int64, q domain.QuotaWindow) (domain.QuotaWindow, error) {
	if err := r.err("quota write"); err != nil {
		return domain.QuotaWindow{}, err
	}
	r.quotas = append(r.quotas, q)
	return q, nil
}

var reportingMachine = domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "devbox"}

// reportEnv has two accounts of one provider; the machine is bound to the
// second, so falling back to "any account of the provider" picks the wrong one.
func reportEnv() (*Service, *failingReads) {
	svc, repo := failedReadEnv()
	bound := int64(12)
	repo.toolAccounts = append(repo.toolAccounts, domain.ToolAccount{
		ID: bound, OwnerUserID: 1, Provider: "anthropic", BillingTier: domain.BillingTierPaid,
	})
	repo.installations = []domain.Installation{{ID: 1, MachineID: 10, Tool: "claude-code", ToolAccountID: &bound}}
	repo.quotas = nil
	svc.stores.ToolAccounts, svc.stores.Installations = repo, repo
	svc.stores.ToolConnections, svc.stores.Quotas = repo, repo
	accountStores := lot1aAccountStores(repo.lot1aOrchRepo)
	accountStores.ToolAccounts, accountStores.Installations, accountStores.ConnectorConfig = repo, repo, repo
	accountStores.LevelOverrides, accountStores.Levels = repo, repo
	accountStores.ToolConnections, accountStores.Quotas = repo, repo
	setTestAccountStores(svc, accountStores)
	return svc, repo
}

func report(t *testing.T, svc *Service, in OutOfCreditInput) error {
	t.Helper()
	_, err := svc.ReportOutOfCredit(context.Background(), reportingMachine, in)
	return err
}

func TestReportPicksNoAccountOnAFailedRead(t *testing.T) {
	byProvider := OutOfCreditInput{Provider: "anthropic", Window: "5h"}
	for _, tc := range []struct {
		read string
		in   OutOfCreditInput
	}{
		{"machine", byProvider},
		{"installations", byProvider},
		{"accounts", byProvider},
		{"installations", OutOfCreditInput{Tool: "claude-code"}},
		{"accounts", OutOfCreditInput{Tool: "claude-code"}},
		{"quota write", byProvider},
	} {
		t.Run(tc.read+" "+tc.in.Tool, func(t *testing.T) {
			svc, repo := reportEnv()
			received := svc.clock.Now()
			repo.fail = tc.read
			assertUnavailable(t, report(t, svc, tc.in))
			if len(repo.quotas) != 0 {
				t.Fatalf("recorded despite the failure: %+v", repo.quotas)
			}
			repo.fail = ""
			retryAt(t, svc, received.Add(time.Minute))
			retryAt(t, svc, received.Add(2*time.Minute))
			if len(repo.quotas) != 1 || repo.quotas[0].ToolAccountID != 12 || !repo.quotas[0].MeasuredAt.Equal(received) {
				t.Fatalf("want one reading on the bound account, dated %s: %+v", received, repo.quotas)
			}
		})
	}
}

func TestUnknownMachineStillFallsBackOnTheProvider(t *testing.T) {
	svc, repo := reportEnv()
	repo.fail = "unknown machine"
	if err := report(t, svc, OutOfCreditInput{Provider: "anthropic"}); err != nil {
		t.Fatal(err)
	}
	if len(repo.quotas) != 1 || repo.quotas[0].ToolAccountID != 10 {
		t.Fatalf("quotas %+v", repo.quotas)
	}
}

func TestReportSentAgainReplacesThePendingOne(t *testing.T) {
	svc, repo := reportEnv()
	first := svc.clock.Now()
	repo.fail = "accounts"
	in := OutOfCreditInput{Provider: "anthropic", Window: "5h"}
	assertUnavailable(t, report(t, svc, in))
	svc.clock.(*stubClock).now = first.Add(3 * time.Minute)
	assertUnavailable(t, report(t, svc, in))
	if len(svc.deferred.entries) != 1 {
		t.Fatalf("entries %d, want 1", len(svc.deferred.entries))
	}
	repo.fail = ""
	retryAt(t, svc, first.Add(4*time.Minute))
	if len(repo.quotas) != 1 || !repo.quotas[0].MeasuredAt.Equal(first.Add(3*time.Minute)) {
		t.Fatalf("quotas %+v", repo.quotas)
	}
}

func TestLateReportLosesAgainstSomethingNewer(t *testing.T) {
	bound := int64(12)
	for name, newer := range map[string]func(*Service, *failingReads){
		"quota reading": func(s *Service, repo *failingReads) {
			repo.quotas = []domain.QuotaWindow{{ToolAccountID: bound, WindowName: "5h", MeasuredAt: s.clock.Now().Add(time.Second)}}
		},
		"success": func(s *Service, _ *failingReads) {
			s.noteFreeAccountSuccess(pauseSuccess{ownerUserID: 1, machineID: 10,
				act: &domain.Action{ID: 41, TargetToolAccountID: &bound}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc, repo := reportEnv()
			received := svc.clock.Now()
			repo.fail = "accounts"
			assertUnavailable(t, report(t, svc, OutOfCreditInput{Provider: "anthropic", Window: "5h"}))
			newer(svc, repo)
			before := len(repo.quotas)
			repo.fail = ""
			retryAt(t, svc, received.Add(time.Minute))
			if len(repo.quotas) != before || len(svc.deferred.entries) != 0 {
				t.Fatalf("applied over something newer: %+v", repo.quotas)
			}
		})
	}
}

func TestReportIsGivenUpAndSaidOnce(t *testing.T) {
	svc, repo := reportEnv()
	log := captureLog(svc)
	received := svc.clock.Now()
	repo.fail = "accounts"
	assertUnavailable(t, report(t, svc, OutOfCreditInput{Provider: "anthropic"}))
	retryAt(t, svc, received.Add(domain.DeferredRetryMax))
	retryAt(t, svc, received.Add(domain.DeferredRetryMax+time.Minute))
	if len(svc.deferred.entries) != 0 || strings.Count(log.String(), "retry given up") != 1 {
		t.Fatalf("entries %d, log:\n%s", len(svc.deferred.entries), log)
	}
}
