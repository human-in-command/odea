package worker

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

func TestActiveHandoffAbandonDecision_LaunchRejected(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	reason, _, silent, skip, rescued := (&Service{}).activeHandoffAbandonDecision(
		context.Background(),
		workerports.ActiveHandoff{
			State:        domain.HandoffStateLaunch,
			ActionState:  domain.ActionStateRejected,
			ActionResult: []byte(`{"status":"rejected","detail":"folder /repo/.claude/worktrees/test missing on this machine (deleted?)"}`),
			ActionID:     func() *int64 { v := int64(42); return &v }(),
			DueAt:        nil,
		},
		now,
	)
	if reason == "" {
		t.Fatal("expected non-empty reason, got empty string")
	}
	if !strings.Contains(reason, "Successor launch action 42 ended in state rejected: folder /repo/.claude/worktrees/test missing on this machine (deleted?)") {
		t.Errorf("unexpected reason: %s", reason)
	}
	if silent || skip || rescued {
		t.Fatal("expected not silent/skip/rescued")
	}
}

func TestActiveHandoffAbandonDecision_LaunchFailed(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	reason, _, silent, skip, rescued := (&Service{}).activeHandoffAbandonDecision(
		context.Background(),
		workerports.ActiveHandoff{
			State:        domain.HandoffStateLaunch,
			ActionState:  domain.ActionStateFailed,
			ActionResult: []byte(`{"status":"failed","error":"exit code 1"}`),
			ActionID:     func() *int64 { v := int64(7); return &v }(),
			DueAt:        nil,
		},
		now,
	)
	if reason == "" {
		t.Fatal("expected non-empty reason")
	}
	if !strings.Contains(reason, "Successor launch action 7 ended in state failed: exit code 1") {
		t.Errorf("unexpected reason: %s", reason)
	}
	if silent || skip || rescued {
		t.Fatal("expected not silent/skip/rescued")
	}
}

func TestActiveHandoffAbandonDecision_LaunchCancelledNoDetail(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	reason, _, silent, skip, rescued := (&Service{}).activeHandoffAbandonDecision(
		context.Background(),
		workerports.ActiveHandoff{
			State:        domain.HandoffStateLaunch,
			ActionState:  domain.ActionStateCancelled,
			ActionResult: []byte(`{"status":"cancelled"}`),
			ActionID:     func() *int64 { v := int64(1); return &v }(),
			DueAt:        nil,
		},
		now,
	)
	if reason == "" {
		t.Fatal("expected non-empty reason")
	}
	if !strings.Contains(reason, "Successor launch action 1 ended in state cancelled, no detail was given.") {
		t.Errorf("unexpected reason: %s", reason)
	}
	if silent || skip || rescued {
		t.Fatal("expected not silent/skip/rescued")
	}
}

func TestActiveHandoffAbandonDecision_LaunchNonTerminalState(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	reason, _, silent, skip, rescued := (&Service{}).activeHandoffAbandonDecision(
		context.Background(),
		workerports.ActiveHandoff{
			State:        domain.HandoffStateLaunch,
			ActionState:  domain.ActionStateDone,
			ActionResult: []byte(`{"session_id": 5}`),
			ActionID:     nil,
			DueAt:        nil,
		},
		now,
	)
	if reason != "" {
		t.Errorf("expected empty reason for non-terminal state, got: %s", reason)
	}
	if silent || skip || rescued {
		t.Fatal("expected not silent/skip/rescued for non-terminal state")
	}
}

func TestLaunchActionAbandonReason_WithoutActionIDCarriesDetail(t *testing.T) {
	reason := launchActionAbandonReason(workerports.ActiveHandoff{
		ActionState:  domain.ActionStateRejected,
		ActionResult: []byte(`{"detail":"folder /gone missing on this machine (deleted?)"}`),
	})
	if !strings.Contains(reason, "Successor launch action ended in state rejected: folder /gone missing on this machine (deleted?)") {
		t.Errorf("unexpected reason: %s", reason)
	}
}

func TestLaunchActionAbandonReason_EmptyNullAndInvalidResult(t *testing.T) {
	actionID := func() *int64 { v := int64(9); return &v }()
	cases := []struct {
		name   string
		result []byte
	}{
		{"empty", nil},
		{"null", []byte(`null`)},
		{"invalid", []byte(`{not json`)},
	}
	for _, tc := range cases {
		reason := launchActionAbandonReason(workerports.ActiveHandoff{
			ActionState:  domain.ActionStateFailed,
			ActionResult: tc.result,
			ActionID:     actionID,
		})
		want := "Successor launch action 9 ended in state failed, no detail was given."
		if reason != want {
			t.Errorf("%s: reason = %q, want %q", tc.name, reason, want)
		}
	}
}

func TestBoundLaunchDetail(t *testing.T) {
	short := "folder /gone missing"
	if got := boundLaunchDetail(short); got != short {
		t.Errorf("short detail was modified: %q", got)
	}
	long := strings.Repeat("a", 500)
	got := boundLaunchDetail(long)
	if len(got) != launchDetailMaxBytes+3 { // cut text plus the 3-byte mark
		t.Errorf("bounded detail length = %d, want %d", len(got), launchDetailMaxBytes+3)
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("bounded detail misses the cut mark: %q", got)
	}
	// A multi-byte detail is cut on a rune boundary: the result stays valid UTF-8.
	multi := strings.Repeat("é", 400) // 800 bytes
	gotMulti := boundLaunchDetail(multi)
	if !utf8.ValidString(gotMulti) {
		t.Errorf("bounded multi-byte detail is not valid UTF-8")
	}
	if !strings.HasSuffix(gotMulti, "…") {
		t.Errorf("bounded multi-byte detail misses the cut mark")
	}
}

func TestActiveHandoffAbandonDecision_DepositedNoteWaitsForPace(t *testing.T) {
	now := time.Date(2026, 12, 27, 1, 0, 0, 0, time.UTC)
	past := now.Add(-10 * time.Minute)
	reason, _, silent, skip, rescued := (&Service{}).activeHandoffAbandonDecision(
		context.Background(),
		workerports.ActiveHandoff{
			State:         domain.HandoffStateNote,
			DueAt:         &past,
			TriggerKind:   domain.HandoffTriggerAuto,
			NoteDeposited: true,
		},
		now,
	)
	if reason != "" || silent || skip || rescued {
		t.Fatalf("deposited note waiting for pace must not be rescued or abandoned, got reason=%q silent=%v skip=%v rescued=%v",
			reason, silent, skip, rescued)
	}

	reason, _, silent, skip, rescued = (&Service{}).activeHandoffAbandonDecision(
		context.Background(),
		workerports.ActiveHandoff{
			State:         domain.HandoffStateNote,
			SessionEnded:  true,
			DueAt:         &past,
			TriggerKind:   domain.HandoffTriggerAuto,
			NoteDeposited: true,
		},
		now,
	)
	if reason == "" || !silent || skip || rescued {
		t.Fatalf("ended session with deposited note must still silently cancel, got reason=%q silent=%v skip=%v rescued=%v",
			reason, silent, skip, rescued)
	}
}
