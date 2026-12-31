package handoff

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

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

func failingWake(t *testing.T) (*wakeTestHarness, *failingReads) {
	t.Helper()
	var reads *failingReads
	h := newWakeTestHarness(t, "claude-sonnet-5-5", "", func(stores *testStores, repo *hibernateWakeTestRepo) {
		reads = &failingReads{lot1aOrchRepo: repo.lot1aOrchRepo, fail: "quotas"}
		stores.Quotas, stores.launches.Quotas, stores.accounts.Quotas = reads, reads, reads
	})
	h.seedHibernated(t, map[string]any{"tool": "claude-code", "model": "claude-sonnet-5-5"})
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
	if len(pendingRetries(h.svc)) != 1 {
		t.Fatalf("want one entry for the session, got %d", len(pendingRetries(h.svc)))
	}
	reads.fail = ""
	if _, err := h.svc.WakeHibernatedHandoffsForThread(h.ctx, 77, nil); err != nil {
		t.Fatal(err)
	}
	if len(pendingRetries(h.svc)) != 0 || len(h.repo.createdActions) != 1 {
		t.Fatalf("entries %d, actions %d", len(pendingRetries(h.svc)), len(h.repo.createdActions))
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
	if len(pendingRetries(h.svc)) != 0 {
		t.Fatalf("a refusal was queued: %d", len(pendingRetries(h.svc)))
	}
}

func TestRetryIsGivenUpAndSaidOnce(t *testing.T) {
	h, _ := failingWake(t)
	log := captureLog(h.svc)
	_, err := h.svc.WakeHibernatedHandoffsForThread(h.ctx, 77, nil)
	assertUnavailable(t, err)

	retryAt(t, h.svc, h.now.Add(domain.DeferredRetryMax-time.Second))
	if len(pendingRetries(h.svc)) != 1 {
		t.Fatal("given up too early")
	}
	retryAt(t, h.svc, h.now.Add(domain.DeferredRetryMax))
	retryAt(t, h.svc, h.now.Add(domain.DeferredRetryMax+time.Minute))
	if len(pendingRetries(h.svc)) != 0 || strings.Count(log.String(), "retry given up") != 1 ||
		!strings.Contains(log.String(), "store down") {
		t.Fatalf("entries %d, log:\n%s", len(pendingRetries(h.svc)), log)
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
			if len(h.repo.createdActions) != tc.launches || len(pendingRetries(h.svc)) != 0 {
				t.Fatalf("launches %d, entries %d", len(h.repo.createdActions), len(pendingRetries(h.svc)))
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
	if len(h.repo.createdActions) != 0 || len(pendingRetries(h.svc)) != 0 {
		t.Fatalf("launches %d, entries %d", len(h.repo.createdActions), len(pendingRetries(h.svc)))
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
	if got := svc.AutoSuccessorConfig(context.Background(), 1); got.Enabled {
		t.Fatalf("decided on unread settings: %+v", got)
	}
	if !strings.Contains(log.String(), "auto successor settings unread") {
		t.Fatalf("the failed read is not said: %q", log)
	}
	repo.fail = ""
	if got := svc.AutoSuccessorConfig(context.Background(), 1); !got.Enabled || got.Threshold != 1000 {
		t.Fatalf("settings = %+v", got)
	}
}
