package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
	"odea/shared/apiv3"
)

type pausedDeliveryRepo struct {
	orchestrationports.DeliveryRepository
	orchestrationports.DeliveryStateRepository
	state domain.DeliverySessionState
	err   error
}

func (r *pausedDeliveryRepo) GetDeliverySessionState(_ context.Context, _ int64) (domain.DeliverySessionState, error) {
	if r.err != nil {
		return domain.DeliverySessionState{}, r.err
	}
	return r.state, nil
}

func (r *pausedDeliveryRepo) GetDeliverySessionStates(_ context.Context, ids []int64) (map[int64]domain.DeliverySessionState, error) {
	if r.err != nil {
		return nil, r.err
	}
	out := make(map[int64]domain.DeliverySessionState, len(ids))
	for _, id := range ids {
		st := r.state
		st.SessionID = id
		out[id] = st
	}
	return out, nil
}

func TestRequestHandoff_ManualOnPausedSessionLaunchesImmediatelyWithoutNote(t *testing.T) {
	cases := []struct {
		name           string
		state          domain.DeliverySessionState
		useBatchReader bool
		wantCause      string
	}{
		{
			name:      "credit paused with null delivery_blocked_author",
			state:     domain.DeliverySessionState{SessionID: 601, CreditPaused: true},
			wantCause: domain.UnavailableCauseExhausted.Label(),
		},
		{
			name:           "suspended via DeliveryState fallback",
			state:          domain.DeliverySessionState{SessionID: 601, Suspended: true},
			useBatchReader: true,
			wantCause:      domain.UnavailableCauseSuspended.Label(),
		},
		{
			name:      "delivery_blocked equals turn",
			state:     domain.DeliverySessionState{SessionID: 601, DeliveryBlocked: "turn"},
			wantCause: domain.UnavailableCauseTurnCut.Label(),
		},
		{
			name:      "turn failure quota",
			state:     domain.DeliverySessionState{SessionID: 601, DeliveryBlockedAuthor: "turn", TurnFailureKind: string(apiv3.TurnFailureQuota)},
			wantCause: domain.UnavailableCauseTurnCut.Label(),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			harness := newWakeTestHarness(t, "claude-opus-5-5", "high")
			// Exhaust anthropic so level arbitration picks google/gemini while keeping level.
			harness.setQuotas(100.0, 15.0)
			deliv := &pausedDeliveryRepo{state: tc.state}
			if tc.useBatchReader {
				harness.svc.stores.DeliveryState = deliv
			} else {
				harness.svc.stores.Delivery = deliv
			}
			bus := &recordingEventBus{}
			harness.svc.bus = bus
			relay := &recordingRelay{HandoffRelayRepository: harness.svc.stores.HandoffRelay}
			harness.svc.stores.HandoffRelay = relay
			owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}

			res, err := harness.svc.RequestHandoff(harness.ctx, owner, harness.sess.ID, RequestHandoffInput{
				Reason: "paused on credit",
			})
			if err != nil {
				t.Fatalf("RequestHandoff: %v", err)
			}
			if res.State != domain.HandoffStateLaunch {
				t.Fatalf("handoff state = %q, want %q", res.State, domain.HandoffStateLaunch)
			}
			if len(relay.lines) != 0 {
				t.Fatalf("expected no handoff-note request breadcrumbs, got %v", relay.lines)
			}
			if len(harness.repo.createdActions) != 1 {
				t.Fatalf("expected 1 spawn action, got %d", len(harness.repo.createdActions))
			}

			params := harness.lastSpawnParams(t)
			if params["tool"] != "gemini" {
				t.Fatalf("spawned tool = %v, want arbitrated gemini", params["tool"])
			}
			if params["fallback_credit"] != true {
				t.Fatalf("fallback_credit = %v, want true", params["fallback_credit"])
			}
			instruction, _ := params["instruction"].(string)
			for _, want := range []string{
				"EMERGENCY RELAUNCH",
				"Cause: " + tc.wantCause + ".",
				"no handoff note from predecessor",
				"triggered by owner",
			} {
				if !strings.Contains(instruction, want) {
					t.Errorf("instruction missing %q\n--- full ---\n%s", want, instruction)
				}
			}
			if strings.Contains(instruction, "Note provided at launch") {
				t.Errorf("no-note rescue must not claim predecessor wrote a note:\n%s", instruction)
			}

			var actionRequested int
			for _, ev := range bus.events {
				if ev.Type == string(domain.LiveTypeActionRequested) && ev.Channel == shared.ActionChannel(harness.sess.MachineID) {
					actionRequested++
				}
			}
			if actionRequested != 1 {
				t.Fatalf("action.requested events on %s = %d, want 1", shared.ActionChannel(harness.sess.MachineID), actionRequested)
			}
		})
	}
}

func TestRequestHandoff_ManualPausedKeepsExplicitChoice(t *testing.T) {
	harness := newWakeTestHarness(t, "claude-opus-5-5", "high")
	harness.svc.stores.Delivery = &pausedDeliveryRepo{
		state: domain.DeliverySessionState{SessionID: 601, CreditPaused: true},
	}
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}

	res, err := harness.svc.RequestHandoff(harness.ctx, owner, harness.sess.ID, RequestHandoffInput{
		Tool:   "gemini",
		Model:  "gemini-4-hydrogen-high",
		Reason: "switch to gemini",
	})
	if err != nil {
		t.Fatalf("RequestHandoff: %v", err)
	}
	if res.State != domain.HandoffStateLaunch {
		t.Fatalf("handoff state = %q, want launch", res.State)
	}
	params := harness.lastSpawnParams(t)
	if params["tool"] != "gemini" || params["model"] != "gemini-4-hydrogen-high" {
		t.Fatalf("explicit choice lost: tool=%v model=%v", params["tool"], params["model"])
	}
}

func TestRequestHandoff_SkipsNoNoteLaunchWhenNotApplicable(t *testing.T) {
	t.Run("normal active session waits for handoff note", func(t *testing.T) {
		harness := newWakeTestHarness(t, "claude-opus-5-5", "high")
		harness.svc.stores.Delivery = &pausedDeliveryRepo{
			state: domain.DeliverySessionState{SessionID: 601},
		}
		owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}
		res, err := harness.svc.RequestHandoff(harness.ctx, owner, harness.sess.ID, RequestHandoffInput{Reason: "relay"})
		if err != nil {
			t.Fatalf("RequestHandoff: %v", err)
		}
		if res.State != domain.HandoffStateNote {
			t.Fatalf("state = %q, want handoff_note", res.State)
		}
		if len(harness.repo.createdActions) != 0 {
			t.Fatalf("expected 0 spawn actions, got %d", len(harness.repo.createdActions))
		}
	})

	t.Run("keep continuation (hibernate) waits for handoff note even when paused", func(t *testing.T) {
		harness := newWakeTestHarness(t, "claude-opus-5-5", "high")
		harness.svc.stores.Delivery = &pausedDeliveryRepo{
			state: domain.DeliverySessionState{SessionID: 601, CreditPaused: true},
		}
		owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}
		res, err := harness.svc.RequestHandoff(harness.ctx, owner, harness.sess.ID, RequestHandoffInput{
			TriggerKind:      domain.HandoffTriggerHibernate,
			KeepContinuation: true,
			Reason:           "hibernate",
		})
		if err != nil {
			t.Fatalf("RequestHandoff: %v", err)
		}
		if res.State != domain.HandoffStateNote {
			t.Fatalf("state = %q, want handoff_note", res.State)
		}
	})

	t.Run("automatic trigger waits for handoff note", func(t *testing.T) {
		harness := newWakeTestHarness(t, "claude-opus-5-5", "high")
		harness.svc.stores.Delivery = &pausedDeliveryRepo{
			state: domain.DeliverySessionState{SessionID: 601, CreditPaused: true},
		}
		owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}
		res, err := harness.svc.RequestHandoff(harness.ctx, owner, harness.sess.ID, RequestHandoffInput{
			TriggerKind: domain.HandoffTriggerAuto,
			Reason:      "auto",
		})
		if err != nil {
			t.Fatalf("RequestHandoff: %v", err)
		}
		if res.State != domain.HandoffStateNote {
			t.Fatalf("state = %q, want handoff_note", res.State)
		}
	})

	t.Run("past credit pause reset waits for handoff note", func(t *testing.T) {
		harness := newWakeTestHarness(t, "claude-opus-5-5", "high")
		past := harness.now.Add(-time.Minute)
		harness.svc.stores.Delivery = &pausedDeliveryRepo{
			state: domain.DeliverySessionState{SessionID: 601, CreditPaused: true, CreditPausedUntil: &past},
		}
		owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}
		res, err := harness.svc.RequestHandoff(harness.ctx, owner, harness.sess.ID, RequestHandoffInput{Reason: "relay"})
		if err != nil {
			t.Fatalf("RequestHandoff: %v", err)
		}
		if res.State != domain.HandoffStateNote {
			t.Fatalf("state = %q, want handoff_note", res.State)
		}
	})

	t.Run("delivery read failure refuses cleanly", func(t *testing.T) {
		harness := newWakeTestHarness(t, "claude-opus-5-5", "high")
		harness.svc.stores.Delivery = &pausedDeliveryRepo{err: errors.New("db down")}
		owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}
		if _, err := harness.svc.RequestHandoff(harness.ctx, owner, harness.sess.ID, RequestHandoffInput{Reason: "relay"}); err == nil {
			t.Fatal("expected error when delivery read fails")
		}
	})
}

var _ = json.Marshal
