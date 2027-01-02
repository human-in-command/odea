package domain

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestWakeWaitCauseOf(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		err       error
		wantCause WakeWaitCause
		wantOK    bool
	}{
		{"nil error", nil, "", false},
		{"transient read failure", ReadFailed(errors.New("db down")), "", false},
		{"unavailable wrapping credit wait", fmt.Errorf("wrap: %w", errors.Join(ErrUnavailable, ErrNoCredit)), "", false},
		{"explicit no credit wait error", &WakeWaitError{Cause: WakeWaitNoCredit, Detail: "all saturated"}, WakeWaitNoCredit, true},
		{"explicit seat levels wait error", &WakeWaitError{Cause: WakeWaitSeatLevels, Detail: "seat forbids"}, WakeWaitSeatLevels, true},
		{"wrapped wake wait error", fmt.Errorf("wake: %w", &WakeWaitError{Cause: WakeWaitNoCredit}), WakeWaitNoCredit, true},
		{"invalid wake wait cause ignored", &WakeWaitError{Cause: WakeWaitCause("unknown")}, "", false},
		{"outside seat levels sentinel", Conflict(apiv3.CodeStructureRefuses, "seat", "wait").WithCause(ErrOutsideLevels), WakeWaitSeatLevels, true},
		{"client ZDR out of credit", NoCreditForProject(ProjectMarks{Name: "acme", ClientZDR: true}, "anthropic", QuotaWindow{}), WakeWaitNoCredit, true},
		{"client ZDR no ZDR model configured", NoModelForProject(ProjectMarks{Name: "acme", ClientZDR: true}, "standard"), "", false},
		{"plain conflict is not credit wait", fmt.Errorf("manual only: %w", ErrConflict), "", false},
		{"not found is not credit wait", ErrNotFound, "", false},
		{"tool suspended is not credit wait", SuspendedRefusal("anthropic", "claude-code"), "", false},
		{"unapproved repo is not credit wait", Conflict(apiv3.CodeRepositoryNotApproved, "repo not approved", "approve"), "", false},
		{"credential unavailable is not credit wait", AccountCredentialUnavailableRefusal(ToolAccount{ID: 1, Provider: "google"}, "box", "pi", "bad key"), "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := WakeWaitCauseOf(tc.err)
			if ok != tc.wantOK || got != tc.wantCause {
				t.Fatalf("WakeWaitCauseOf(%v) = (%q, %v), want (%q, %v)", tc.err, got, ok, tc.wantCause, tc.wantOK)
			}
		})
	}

	waitErr := &WakeWaitError{Cause: WakeWaitNoCredit, Detail: "all out of credit"}
	if !errors.Is(waitErr, ErrConflict) {
		t.Fatal("WakeWaitError must unwrap to ErrConflict")
	}
}

func TestArbiterHasCreditBlockedModel(t *testing.T) {
	t.Parallel()

	model := AvailableModel{ID: "claude-sonnet-5-5", Tool: "claude-code", Account: "anthropic", ToolAccountID: 10, Rank: AdvancedRank}
	key := model.DecisionKey()

	cases := []struct {
		name     string
		setup    func(a *Arbiter, accounts map[string]QuotaAccount)
		models   []AvailableModel
		wantWait bool
	}{
		{"no models", func(*Arbiter, map[string]QuotaAccount) {}, nil, false},
		{"healthy model", func(*Arbiter, map[string]QuotaAccount) {}, []AvailableModel{model}, false},
		{"quota paused", func(a *Arbiter, _ map[string]QuotaAccount) {
			a.QuotaPaused[quotaFlagKey(key, "")] = true
		}, []AvailableModel{model}, true},
		{"saturated quota", func(_ *Arbiter, accs map[string]QuotaAccount) {
			accs[key] = QuotaAccount{Provider: "anthropic", Quotas: map[string]float64{"5h": 100.0}}
		}, []AvailableModel{model}, true},
		{"local busy", func(a *Arbiter, _ map[string]QuotaAccount) {
			a.LocalUnavailable[key] = "local_busy"
		}, []AvailableModel{model}, true},
		{"local full", func(a *Arbiter, _ map[string]QuotaAccount) {
			a.LocalUnavailable[key] = "local_full"
		}, []AvailableModel{model}, true},
		{"local unavailable is not temporary capacity wait", func(a *Arbiter, _ map[string]QuotaAccount) {
			a.LocalUnavailable[key] = "local_unavailable"
		}, []AvailableModel{model}, false},
		{"manual only even if saturated", func(a *Arbiter, accs map[string]QuotaAccount) {
			a.ManualOnly[key] = true
			accs[key] = QuotaAccount{Provider: "anthropic", Quotas: map[string]float64{"5h": 100.0}}
		}, []AvailableModel{model}, false},
		{"suspended even if quota paused", func(a *Arbiter, _ map[string]QuotaAccount) {
			a.Suspended[key] = true
			a.QuotaPaused[quotaFlagKey(key, "")] = true
		}, []AvailableModel{model}, false},
		{"unusable key even if quota paused", func(a *Arbiter, _ map[string]QuotaAccount) {
			a.UnusableKey = map[string]bool{key: true}
			a.QuotaPaused[quotaFlagKey(key, "")] = true
		}, []AvailableModel{model}, false},
		{"zdr excluded even if saturated", func(a *Arbiter, accs map[string]QuotaAccount) {
			a.ZDROnly = true
			accs[key] = QuotaAccount{Provider: "anthropic", Quotas: map[string]float64{"5h": 100.0}}
		}, []AvailableModel{model}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			arb := NewDefaultArbiter()
			accs := map[string]QuotaAccount{}
			tc.setup(&arb, accs)
			if got := arb.HasCreditBlockedModel(tc.models, accs); got != tc.wantWait {
				t.Fatalf("HasCreditBlockedModel() = %v, want %v", got, tc.wantWait)
			}
		})
	}
}

func TestWakeWaitingHandoffLine(t *testing.T) {
	t.Parallel()

	if !IsAddedHandoffLine(HandoffLineStageWakeWaiting) {
		t.Fatal("wake_waiting must be an added handoff line")
	}
	if IsSameHandoffLine(HandoffLineStageWakeWaiting, HandoffLineStageNoteDeposited) {
		t.Fatal("wake_waiting must not overwrite note_deposited")
	}
	if !IsSameHandoffLine(HandoffLineStageWakeWaiting, HandoffLineStageWakeWaiting) {
		t.Fatal("wake_waiting must deduplicate against itself")
	}
	if IsSameHandoffLine(HandoffLineStageLaunchRequested, HandoffLineStageWakeWaiting) {
		t.Fatal("launch_requested must not overwrite wake_waiting")
	}

	if ownerCredit := HandoffWakeWaitingContent("dev@box#Worker", WakeWaitNoCredit); !strings.Contains(ownerCredit, "waits for credit") {
		t.Fatalf("owner no_credit content = %q, want credit wait message", ownerCredit)
	}
	ownerSeat := HandoffWakeWaitingContent("dev@box#Worker", WakeWaitSeatLevels)
	if !strings.Contains(ownerSeat, "seat") || strings.Contains(ownerSeat, "credit") {
		t.Fatalf("owner seat_levels content = %q, want neutral seat message without credit", ownerSeat)
	}

	causes := AllWakeWaitCauses()
	if len(causes) != 2 {
		t.Fatalf("AllWakeWaitCauses() = %v, want 2 causes", causes)
	}
	for _, cause := range causes {
		if !cause.Valid() {
			t.Fatalf("AllWakeWaitCauses() returned invalid cause %q", cause)
		}
		event := InvitedEvent{
			Cause: InviteCauseHandoff,
			Handoff: &HandoffDetail{
				Stage:                HandoffLineStageWakeWaiting,
				HandoffID:            9,
				Predecessor:          "dev@box#Worker",
				PredecessorSessionID: 7,
				WaitCause:            cause,
				Reason:               "private",
			},
		}
		if err := event.Required(); err != nil {
			t.Fatalf("Required(%s): %v", cause, err)
		}
		content, shared, _ := sharedLine(t, event)
		want := &HandoffDetail{
			Stage:                HandoffLineStageWakeWaiting,
			Predecessor:          "dev@box#Worker",
			PredecessorSessionID: 7,
		}
		if !reflect.DeepEqual(shared.Handoff, want) {
			t.Fatalf("shared(%s) = %+v, want %+v (WaitCause must stay owner-only)", cause, shared.Handoff, want)
		}
		if content != "handoff: wake-up of dev@box#Worker is waiting" {
			t.Fatalf("shared content(%s) = %q, want neutral line", cause, content)
		}
	}
}
