package handoff

import (
	"testing"
	"time"

	"odea/server/internal/domain"
)

func quietSleeper(t *testing.T, participation domain.SleepingParticipation) *wakeTestHarness {
	t.Helper()
	harness := newWakeTestHarness(t, "claude-sonnet-5-5", "")
	handoffID := harness.seedHibernated(t, map[string]any{"tool": "claude-code", "model": "claude-sonnet-5-5"})
	harness.repo.sleeping = map[int64]domain.SleepingParticipation{handoffID: participation}
	return harness
}

func TestAQuietSleeperWakesOnlyWhenCalled(t *testing.T) {
	plain := domain.Message{Content: "hello @dev"}
	for name, example := range map[string]struct {
		participation domain.SleepingParticipation
		isHuman       bool
		woken         int
	}{
		"ordinary, an agent writes":     {domain.SleepingParticipationOrdinary, false, 1},
		"ordinary, a person writes":     {domain.SleepingParticipationOrdinary, true, 1},
		"quiet, an agent mentions it":   {domain.SleepingParticipationQuiet, false, 0},
		"quiet, another person writes":  {domain.SleepingParticipationQuiet, true, 0},
		"quiet, a message calls it":     {domain.SleepingParticipationQuietCalled, false, 1},
		"quiet, its owner writes to it": {domain.SleepingParticipationQuietCalled, true, 1},
	} {
		t.Run(name, func(t *testing.T) {
			harness := quietSleeper(t, example.participation)
			woken, asleep, err := harness.svc.WakeHibernatedHandoffsForMessage(harness.ctx, 77, nil, plain, nil, example.isHuman)
			if err != nil || woken != example.woken || len(harness.repo.createdActions) != example.woken {
				t.Fatalf("woken %d, launches %d, err %v, want %d", woken, len(harness.repo.createdActions), err, example.woken)
			}
			if isLeft := len(asleep) == 1 && asleep[0].IsQuiet; isLeft != (example.woken == 0) {
				t.Errorf("left asleep = %+v", asleep)
			}
		})
	}
}

func TestAQuietSleeperAndTheOtherWakeUps(t *testing.T) {
	harness := quietSleeper(t, domain.SleepingParticipationQuiet)
	if woken, err := harness.svc.WakeHibernatedHandoffsForThread(harness.ctx, 77, nil); err != nil || woken != 0 {
		t.Fatalf("a newcomer wakes it: %d, %v", woken, err)
	}
	if woken, err := harness.svc.WakeHibernatedLineOfSession(harness.ctx, 77, harness.sess.ID); err != nil || woken != 1 {
		t.Fatalf("a wake-up meant for its line = %d, %v, want 1", woken, err)
	}
}

func TestAnUnreadParticipationIsRetried(t *testing.T) {
	harness := quietSleeper(t, domain.SleepingParticipationQuietCalled)
	harness.repo.sleepingErr = domain.ReadFailed(errStoreDown)
	_, err := harness.svc.WakeHibernatedHandoffsForThread(harness.ctx, 77, nil)
	assertUnavailable(t, err)
	harness.repo.sleepingErr = nil
	retryAt(t, harness.svc, harness.now.Add(time.Minute))
	if len(harness.repo.createdActions) != 1 {
		t.Fatalf("launches after the retry = %d, want 1", len(harness.repo.createdActions))
	}
}
