package launch

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

// #1980: what a failed read left undone is retried without a new event.

func (r *failingReads) UpsertToolAccount(_ context.Context, acc domain.ToolAccount) (domain.ToolAccount, error) {
	if err := r.err("account write"); err != nil {
		return domain.ToolAccount{}, err
	}
	for i := range r.toolAccounts {
		if r.toolAccounts[i].Provider == acc.Provider {
			r.toolAccounts[i].Capabilities = acc.Capabilities
		}
	}
	return acc, nil
}

func captureLog(svc *Service) *strings.Builder {
	out := &strings.Builder{}
	svc.logger = slog.New(slog.NewTextHandler(out, nil))
	return out
}

func retryAt(t *testing.T, svc *Service, at time.Time) int {
	t.Helper()
	svc.clock.(*stubClock).now = at
	settled, err := svc.RetryDeferred(context.Background())
	if err != nil {
		t.Fatalf("RetryDeferred: %v", err)
	}
	return settled
}

func TestRetryListIsBounded(t *testing.T) {
	var list deferredList
	for i := range domain.DeferredRetryEntries {
		if !list.put(fmt.Sprint(i), deferredEntry{}) {
			t.Fatalf("entry %d refused", i)
		}
	}
	if list.put("one more", deferredEntry{}) {
		t.Fatal("the list took an entry past its bound")
	}
	if !list.put("0", deferredEntry{}) {
		t.Fatal("an entry already held must still be replaced")
	}
}

// pausedEnv is failedReadEnv with its paid account made free and a launch on it.
func pausedEnv() (*Service, *failingReads, domain.Action) {
	svc, repo := failedReadEnv()
	repo.toolAccounts[0].BillingTier = domain.BillingTierFree
	svc.stores.ToolAccounts = repo
	accountStores := lot1aAccountStores(repo.lot1aOrchRepo)
	accountStores.ToolAccounts, accountStores.Installations, accountStores.ConnectorConfig = repo, repo, repo
	accountStores.Quotas, accountStores.LevelOverrides, accountStores.Levels = repo, repo, repo
	setTestAccountStores(svc, accountStores)
	account := repo.toolAccounts[0].ID
	act := domain.Action{ID: 40, TargetToolAccountID: &account}
	return svc, repo, act
}

func pauseOf(repo *failingReads) *domain.AccountBackoff {
	return domain.ReadAccountBackoff(repo.toolAccounts[0].Capabilities, "")
}

func TestLatePauseIsDatedFromTheFailure(t *testing.T) {
	svc, repo, act := pausedEnv()
	failedAt := svc.clock.Now()
	repo.fail = "accounts"
	svc.recordFreeAccountFailureBackoff(context.Background(), 1, 10, act, nil, "quota exceeded", nil, failedAt)
	if pauseOf(repo) != nil {
		t.Fatal("paused despite the failed read")
	}
	repo.fail = ""
	if n := retryAt(t, svc, failedAt.Add(10*time.Minute)); n != 1 {
		t.Fatalf("settled %d, want 1", n)
	}
	if got := pauseOf(repo); got == nil || !got.At.Equal(failedAt) {
		t.Fatalf("pause = %+v, want dated %s", got, failedAt)
	}
}

func TestLatePauseIsDroppedAfterASuccess(t *testing.T) {
	for name, succeed := range map[string]func(*Service, *failingReads, domain.Action){
		"launch": func(s *Service, _ *failingReads, act domain.Action) {
			done := domain.Action{ID: 41, Type: domain.ActionTypeSessionSpawn, State: domain.ActionStateDone,
				TargetToolAccountID: act.TargetToolAccountID}
			s.updateFreeAccountBackoffAfterAction(context.Background(),
				domain.Actor{UserID: 1, MachineID: 10}, done, ActionResultInput{}, nil, s.clock.Now())
		},
		"turn": func(s *Service, repo *failingReads, act domain.Action) {
			repo.spawnActions = map[int64]domain.Action{501: act}
			s.clearFreeAccountBackoffAfterTurn(context.Background(), domain.SessionDetail{
				Session: domain.Session{ID: 501}, MachineID: 10, OwnerUserID: 1,
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc, repo, act := pausedEnv()
			failedAt := svc.clock.Now()
			repo.fail = "accounts"
			svc.recordFreeAccountFailureBackoff(context.Background(), 1, 10, act, nil, "quota exceeded", nil, failedAt)
			succeed(svc, repo, act)
			repo.fail = ""
			retryAt(t, svc, failedAt.Add(time.Minute))
			if pauseOf(repo) != nil || len(svc.deferred.entries) != 0 {
				t.Fatalf("pause %+v over a success, entries %d", pauseOf(repo), len(svc.deferred.entries))
			}
		})
	}
}

func TestPendingPauseIsOnePerAccount(t *testing.T) {
	svc, repo, act := pausedEnv()
	failedAt := svc.clock.Now()
	repo.fail = "account write"
	for i := range 2 {
		svc.recordFreeAccountFailureBackoff(context.Background(), 1, 10, act, nil, "quota exceeded", nil,
			failedAt.Add(time.Duration(i)*time.Minute))
	}
	if len(svc.deferred.entries) != 1 {
		t.Fatalf("entries %d, want 1", len(svc.deferred.entries))
	}
	repo.fail = ""
	retryAt(t, svc, failedAt.Add(5*time.Minute))
	if got := pauseOf(repo); got == nil || got.N != 1 || !got.At.Equal(failedAt.Add(time.Minute)) {
		t.Fatalf("pause = %+v, want one, dated from the last failure", got)
	}
}

func succeededTurns(svc *Service, n int, same bool) {
	for i := range n {
		id := int64(1000)
		if !same {
			id += int64(i)
		}
		svc.noteFreeAccountSuccess(pauseSuccess{ownerUserID: 1, machineID: 10,
			sess: &domain.SessionDetail{Session: domain.Session{ID: id}}})
	}
}

func TestPauseDroppedForTooManySuccessesIsSaid(t *testing.T) {
	for name, tc := range map[string]struct {
		same   bool
		paused bool
	}{
		"one session again and again": {true, true},
		"too many sessions":           {false, false},
	} {
		t.Run(name, func(t *testing.T) {
			svc, repo, act := pausedEnv()
			log := captureLog(svc)
			failedAt := svc.clock.Now()
			repo.fail = "accounts"
			svc.recordFreeAccountFailureBackoff(context.Background(), 1, 10, act, nil, "quota exceeded", nil, failedAt)
			succeededTurns(svc, domain.DeferredRetrySuccesses+1, tc.same)
			repo.fail = ""
			retryAt(t, svc, failedAt.Add(time.Minute))
			retryAt(t, svc, failedAt.Add(2*time.Minute))
			said := strings.Count(log.String(), "too many successes")
			if (pauseOf(repo) != nil) != tc.paused || (said == 1) == tc.paused || said > 1 {
				t.Fatalf("pause %+v, said %d times", pauseOf(repo), said)
			}
		})
	}
}
