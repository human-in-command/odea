package orchestration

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

func (r *failingReads) GetSessionHandoffMetadata(ctx context.Context, sessionID int64) (string, string, *int64, error) {
	if err := r.err("session metadata"); err != nil {
		return "", "", nil, err
	}
	return r.lot1aOrchRepo.GetSessionHandoffMetadata(ctx, sessionID)
}

func (r *failingReads) GetSessionLastSpawnAction(ctx context.Context, sessionID int64) (*domain.Action, error) {
	if err := r.err("last spawn"); err != nil {
		return nil, err
	}
	return r.lot1aOrchRepo.GetSessionLastSpawnAction(ctx, sessionID)
}

func (r *failingReads) GetUserAutoSuccessorConfig(ctx context.Context, userID int64) (domain.UserAutoSuccessorConfig, error) {
	if err := r.err("auto successor"); err != nil {
		return domain.UserAutoSuccessorConfig{}, err
	}
	return r.lot1aOrchRepo.GetUserAutoSuccessorConfig(ctx, userID)
}

// UpsertToolAccount keeps what is written, so a pause can be read back.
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

func failingWake(t *testing.T) (*wakeTestHarness, *failingReads) {
	t.Helper()
	h := newWakeTestHarness(t, "claude-sonnet-5-5", "")
	h.seedHibernated(t, map[string]any{"tool": "claude-code", "model": "claude-sonnet-5-5"})
	reads := &failingReads{lot1aOrchRepo: h.repo.lot1aOrchRepo, fail: "quotas"}
	h.svc.stores.Quotas = reads
	return h, reads
}

func TestFailedWakeIsRetriedWithoutANewMessage(t *testing.T) {
	h, reads := failingWake(t)
	_, err := h.svc.WakeHibernatedHandoffsForThread(h.ctx, 77, nil)
	assertUnavailable(t, err)

	if n := retryAt(t, h.svc, h.now.Add(time.Minute)); n != 0 || len(h.repo.createdActions) != 0 {
		t.Fatalf("still failing: settled %d, actions %d", n, len(h.repo.createdActions))
	}
	reads.fail = ""
	if n := retryAt(t, h.svc, h.now.Add(2*time.Minute)); n != 1 {
		t.Fatalf("settled %d, want 1", n)
	}
	retryAt(t, h.svc, h.now.Add(3*time.Minute))
	if len(h.repo.createdActions) != 1 {
		t.Fatalf("want one launch, got %d", len(h.repo.createdActions))
	}
}

func TestSessionWokenByAMessageLeavesTheRetryList(t *testing.T) {
	h, reads := failingWake(t)
	for range 2 {
		_, err := h.svc.WakeHibernatedHandoffsForThread(h.ctx, 77, nil)
		assertUnavailable(t, err)
	}
	if len(h.svc.deferred.entries) != 1 {
		t.Fatalf("want one entry for the session, got %d", len(h.svc.deferred.entries))
	}
	reads.fail = ""
	if _, err := h.svc.WakeHibernatedHandoffsForThread(h.ctx, 77, nil); err != nil {
		t.Fatal(err)
	}
	if len(h.svc.deferred.entries) != 0 || len(h.repo.createdActions) != 1 {
		t.Fatalf("entries %d, actions %d", len(h.svc.deferred.entries), len(h.repo.createdActions))
	}
}

func TestRefusedWakeIsNotRetried(t *testing.T) {
	h := newWakeTestHarness(t, "claude-sonnet-5-5", "")
	h.seedHibernated(t, map[string]any{"tool": "claude-code", "model": "claude-sonnet-5-5"})
	spent := 100.0
	for i := range h.repo.quotas {
		h.repo.quotas[i].Utilization = &spent
	}
	if _, err := h.svc.WakeHibernatedHandoffsForThread(h.ctx, 77, nil); err == nil {
		t.Fatal("want the wake-up refused")
	}
	if len(h.svc.deferred.entries) != 0 {
		t.Fatalf("a refusal was queued: %d", len(h.svc.deferred.entries))
	}
}

func TestRetryIsGivenUpAndSaidOnce(t *testing.T) {
	h, _ := failingWake(t)
	log := captureLog(h.svc)
	_, err := h.svc.WakeHibernatedHandoffsForThread(h.ctx, 77, nil)
	assertUnavailable(t, err)

	retryAt(t, h.svc, h.now.Add(domain.DeferredRetryMax-time.Second))
	if len(h.svc.deferred.entries) != 1 {
		t.Fatal("given up too early")
	}
	retryAt(t, h.svc, h.now.Add(domain.DeferredRetryMax))
	retryAt(t, h.svc, h.now.Add(domain.DeferredRetryMax+time.Minute))
	if len(h.svc.deferred.entries) != 0 || strings.Count(log.String(), "retry given up") != 1 ||
		!strings.Contains(log.String(), "store down") {
		t.Fatalf("entries %d, log:\n%s", len(h.svc.deferred.entries), log)
	}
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
	account := repo.toolAccounts[0].ID
	act := domain.Action{ID: 40, TargetToolAccountID: &account}
	return svc, repo, act
}

func pauseOf(repo *failingReads) *domain.AccountBackoff {
	return domain.ReadAccountBackoff(repo.toolAccounts[0].Capabilities)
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

// failingList makes the list of the sleeping handoffs of a thread fail.
type failingList struct {
	*hibernateWakeTestRepo
	down, closed bool
}

func (r *failingList) ListHibernatedHandoffIDsForThread(ctx context.Context, threadID int64, exclude *int64) ([]int64, error) {
	if r.down {
		return nil, errStoreDown
	}
	if r.closed {
		return nil, nil
	}
	return r.hibernateWakeTestRepo.ListHibernatedHandoffIDsForThread(ctx, threadID, exclude)
}

func (r *failingList) GetHandoffByID(_ context.Context, id int64) (domain.Handoff, error) {
	for _, h := range r.handoffs {
		if h.ID == id {
			return h, nil
		}
	}
	return domain.Handoff{}, domain.ErrNotFound
}

func TestUnlistedThreadIsRetried(t *testing.T) {
	for name, tc := range map[string]struct {
		sleptAfter time.Duration
		launches   int
	}{
		"asleep at the failure": {-time.Minute, 1},
		"put to sleep later":    {time.Second, 0},
	} {
		t.Run(name, func(t *testing.T) {
			h := newWakeTestHarness(t, "claude-sonnet-5-5", "")
			h.seedHibernated(t, map[string]any{"tool": "claude-code", "model": "claude-sonnet-5-5"})
			asleep := h.repo.handoffs[h.sess.ID]
			asleep.RequestedAt = h.now.Add(tc.sleptAfter)
			h.repo.handoffs[h.sess.ID] = asleep
			list := &failingList{hibernateWakeTestRepo: h.repo, down: true}
			h.svc.stores.WarmHibernate, h.svc.stores.HandoffCore = list, list

			if _, err := h.svc.WakeHibernatedHandoffsForThread(h.ctx, 77, nil); err == nil {
				t.Fatal("want the failed read")
			}
			list.down = false
			retryAt(t, h.svc, h.now.Add(time.Minute))
			if len(h.repo.createdActions) != tc.launches || len(h.svc.deferred.entries) != 0 {
				t.Fatalf("launches %d, entries %d", len(h.repo.createdActions), len(h.svc.deferred.entries))
			}
		})
	}
}

func TestThreadClosedBeforeTheRetryWakesNothing(t *testing.T) {
	h, reads := failingWake(t)
	list := &failingList{hibernateWakeTestRepo: h.repo}
	h.svc.stores.WarmHibernate = list
	_, err := h.svc.WakeHibernatedHandoffsForThread(h.ctx, 77, nil)
	assertUnavailable(t, err)

	reads.fail, list.closed = "", true
	retryAt(t, h.svc, h.now.Add(time.Minute))
	if len(h.repo.createdActions) != 0 || len(h.svc.deferred.entries) != 0 {
		t.Fatalf("launches %d, entries %d", len(h.repo.createdActions), len(h.svc.deferred.entries))
	}
}

// succeededTurns records the first turn of n sessions, the same one when same.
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

func TestInheritedSetupReadFailureHandsNothingOff(t *testing.T) {
	for _, read := range []string{"session metadata", "last spawn"} {
		for name, in := range map[string]RequestHandoffInput{
			"handoff":     {Level: "standard", Reason: "context full"},
			"hibernation": {Reason: "asleep", KeepContinuation: true},
		} {
			t.Run(name+": "+read, func(t *testing.T) {
				svc, repo := failedReadEnv()
				svc.stores.HandoffInventory = repo
				repo.fail = read
				_, err := svc.RequestHandoff(context.Background(), failedReadOperator, 501, in)
				assertUnavailable(t, err)
				if len(repo.handoffs) != 0 || len(repo.createdActions) != 0 {
					t.Fatalf("handed off despite the failed read: %+v", repo.handoffs)
				}
			})
		}
	}
}

func TestUnreadAutoSuccessorSettingsDecideNothingAndAreSaid(t *testing.T) {
	svc, repo := failedReadEnv()
	svc.stores.ConnectorTelemetry = repo
	repo.autoCfg = domain.UserAutoSuccessorConfig{Enabled: true, Threshold: 1000}
	log := captureLog(svc)
	repo.fail = "auto successor"
	if got := svc.autoSuccessorConfig(context.Background(), 1); got.Enabled {
		t.Fatalf("decided on unread settings: %+v", got)
	}
	if !strings.Contains(log.String(), "auto successor settings unread") {
		t.Fatalf("the failed read is not said: %q", log)
	}
	repo.fail = ""
	if got := svc.autoSuccessorConfig(context.Background(), 1); !got.Enabled || got.Threshold != 1000 {
		t.Fatalf("settings = %+v", got)
	}
}
