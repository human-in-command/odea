package handoff

import (
	"context"
	"testing"
	"time"

	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type returnGuardEphemeral struct {
	fakeKVEphemeral
}

func (e *returnGuardEphemeral) GetPresence(context.Context, int64) (*ports.SessionPresence, error) {
	return nil, nil
}

func (e *returnGuardEphemeral) UpsertPresence(context.Context, ports.SessionPresence, time.Duration) error {
	return nil
}

func (e *returnGuardEphemeral) UpsertPresencesBatch(context.Context, []ports.SessionPresence, time.Duration) error {
	return nil
}

func (e *returnGuardEphemeral) GetPresences(context.Context, []int64) (map[int64]ports.SessionPresence, error) {
	return nil, nil
}

func setupReturnGuardHarness(t *testing.T, doneAt, retAt time.Time) (*wakeTestHarness, *stubClock, domain.Actor) {
	t.Helper()
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	h.repo.autoCfg = domain.UserAutoSuccessorConfig{Enabled: true, Threshold: 300000}
	h.repo.recentReturns = map[int64]domain.SuccessorRecentReturn{
		h.sess.ID: {DoneAt: &doneAt, ReturnedAt: &retAt},
	}
	h.svc.stores.HandoffRelay = agoraLaunchedGuardRelay{HandoffRelayRepository: h.svc.stores.HandoffRelay}
	h.svc.stores.HandoffReminders = nil
	clk := h.svc.clock.(*stubClock)
	clk.now = retAt
	h.svc.ephemeral = &returnGuardEphemeral{}
	machActor := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "devbox"}
	return h, clk, machActor
}

func pushMetric(t *testing.T, h *wakeTestHarness, machActor domain.Actor, used, ctxMax int, nature, state string) runtimeapp.ConnectorSessionAck {
	t.Helper()
	inTurnFalse := false
	acks, err := runtimeBeside(h.svc, h.repo).PutConnectorSessionMetrics(h.ctx, machActor, []runtimeapp.ConnectorSessionMetricInput{
		{
			SessionID:   h.sess.ID,
			Tool:        "claude-code",
			ContextUsed: &used,
			ContextMax:  &ctxMax,
			InTurn:      &inTurnFalse,
			Nature:      nature,
			MetricState: state,
		},
	})
	if err != nil {
		t.Fatalf("PutConnectorSessionMetrics: %v", err)
	}
	if len(acks) != 1 || !acks[0].Taken {
		t.Fatalf("unexpected acks: %+v", acks)
	}
	return acks[0]
}

func TestAutoHandoffReturnCooldownLightStartVsLoop(t *testing.T) {
	t.Parallel()
	doneAt := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	retAt := doneAt.Add(2 * time.Minute)

	t.Run("light start then filled hands over before 30 minutes", func(t *testing.T) {
		t.Parallel()
		h, clk, machActor := setupReturnGuardHarness(t, doneAt, retAt)

		clk.now = retAt.Add(time.Minute)
		ack := pushMetric(t, h, machActor, 25000, 200000, "fill", "ok")
		if ack.AutoHandoffTriggered {
			t.Fatal("did not expect auto-handoff at 25k context")
		}

		clk.now = retAt.Add(12 * time.Minute)
		ack = pushMetric(t, h, machActor, 165000, 200000, "fill", "ok")
		if !ack.AutoHandoffTriggered {
			t.Fatal("expected light-start session that filled up to trigger auto-handoff before 30m")
		}
	})

	t.Run("start close to threshold stays blocked until 30m then triggers on first try after guard", func(t *testing.T) {
		t.Parallel()
		h, clk, machActor := setupReturnGuardHarness(t, doneAt, retAt)

		clk.now = retAt.Add(2 * time.Minute)
		ack := pushMetric(t, h, machActor, 140000, 200000, "fill", "ok")
		if ack.AutoHandoffTriggered {
			t.Fatal("did not expect auto-handoff at 140k context")
		}

		clk.now = retAt.Add(22 * time.Minute)
		ack = pushMetric(t, h, machActor, 165000, 200000, "fill", "ok")
		if ack.AutoHandoffTriggered {
			t.Fatal("expected close-to-threshold start to be blocked before 30m")
		}
		if !h.svc.isAutoHandoffRefusalOnCooldown(h.ctx, h.sess.ID, retAt.Add(25*time.Minute)) {
			t.Fatal("expected refusal cooldown to remain active at +25m")
		}
		if h.svc.isAutoHandoffRefusalOnCooldown(h.ctx, h.sess.ID, retAt.Add(30*time.Minute)) {
			t.Fatal("expected refusal cooldown to expire at end of 30m guard")
		}

		clk.now = retAt.Add(29 * time.Minute)
		ack = pushMetric(t, h, machActor, 170000, 200000, "fill", "ok")
		if ack.AutoHandoffTriggered {
			t.Fatal("expected close-to-threshold start to stay blocked at +29m")
		}

		clk.now = retAt.Add(30 * time.Minute)
		ack = pushMetric(t, h, machActor, 175000, 200000, "fill", "ok")
		if !ack.AutoHandoffTriggered {
			t.Fatal("expected first try after 30m guard end to trigger auto-handoff")
		}
	})

	t.Run("cumulative or failed low metrics do not bypass post-return guard", func(t *testing.T) {
		t.Parallel()
		h, clk, machActor := setupReturnGuardHarness(t, doneAt, retAt)

		clk.now = retAt.Add(time.Minute)
		_ = pushMetric(t, h, machActor, 1000, 200000, "cumulative", "ok")
		_ = pushMetric(t, h, machActor, 0, 200000, "fill", "failed")

		clk.now = retAt.Add(10 * time.Minute)
		ack := pushMetric(t, h, machActor, 165000, 200000, "fill", "ok")
		if ack.AutoHandoffTriggered {
			t.Fatal("cumulative/failed low readings must not count as a light start")
		}
	})

	t.Run("expired post-return guard with handoff_in_progress refusal records normal cooldown", func(t *testing.T) {
		t.Parallel()
		h, clk, _ := setupReturnGuardHarness(t, doneAt, retAt)
		later := retAt.Add(3 * time.Hour)
		clk.now = later
		ctxUsed, thresh := 165000, 160000
		err := domain.Conflict(apiv3.CodeHandoffInProgress, "Session already has an active handoff in progress.", "Wait.")
		h.svc.recordAutoHandoffRefusalForError(h.ctx, h.sess.ID, &ctxUsed, &thresh, err, later)
		if !h.svc.isAutoHandoffRefusalOnCooldown(h.ctx, h.sess.ID, later.Add(14*time.Minute)) {
			t.Fatal("expected normal 15m refusal cooldown to stay active at +14m after guard expired")
		}
		if h.svc.isAutoHandoffRefusalOnCooldown(h.ctx, h.sess.ID, later.Add(15*time.Minute)) {
			t.Fatal("expected normal 15m refusal cooldown to expire at +15m")
		}
	})
}

type fakeKVEphemeral struct {
	ports.PresenceStore
	ports.KVStore
	kv map[string][]byte
}

func (f *fakeKVEphemeral) SetKV(_ context.Context, key string, value []byte, _ time.Duration) error {
	if f.kv == nil {
		f.kv = make(map[string][]byte)
	}
	cp := make([]byte, len(value))
	copy(cp, value)
	f.kv[key] = cp
	return nil
}

func (f *fakeKVEphemeral) GetKV(_ context.Context, key string) ([]byte, bool, error) {
	v, ok := f.kv[key]
	return v, ok, nil
}

func (f *fakeKVEphemeral) GetAndDeleteKV(_ context.Context, key string) ([]byte, bool, error) {
	v, ok := f.kv[key]
	if ok {
		delete(f.kv, key)
	}
	return v, ok, nil
}

func TestAutoHandoffRefusalCooldown(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	svc := &Service{}
	svc.recordAutoHandoffRefusal(ctx, 42, now)
	if !svc.isAutoHandoffRefusalOnCooldown(ctx, 42, now.Add(5*time.Minute)) {
		t.Fatal("expected refusal cooldown to remain active after 5 minutes")
	}
	if svc.isAutoHandoffRefusalOnCooldown(ctx, 42, now.Add(16*time.Minute)) {
		t.Fatal("expected refusal cooldown to expire after 16 minutes")
	}
}
