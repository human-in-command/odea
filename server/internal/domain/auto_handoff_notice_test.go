package domain

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestDecideAutoHandoffNotice(t *testing.T) {
	now := time.Date(2026, 12, 27, 1, 0, 0, 0, time.UTC)
	cleanGuard := AutoHandoffGuard{LaunchedByAgora: true, OwnerUserID: 1}
	inTurnEval := AutoHandoffTriggerEval{Eligible: false, SkipReason: "in_turn", EffectiveThreshold: 160000}

	cases := []struct {
		name              string
		eval              AutoHandoffTriggerEval
		guard             AutoHandoffGuard
		onCooldown        bool
		onRefusalCooldown bool
		postReturnBlocked bool
		want              AutoHandoffNoticeAction
	}{
		{
			name:  "in-turn eligible sends notice",
			eval:  inTurnEval,
			guard: cleanGuard,
			want:  AutoHandoffNoticeSend,
		},
		{
			name:  "under threshold clears notice",
			eval:  AutoHandoffTriggerEval{SkipReason: "under_threshold", EffectiveThreshold: 160000},
			guard: cleanGuard,
			want:  AutoHandoffNoticeClear,
		},
		{
			name:  "disabled clears notice",
			eval:  AutoHandoffTriggerEval{SkipReason: "disabled", EffectiveThreshold: 160000},
			guard: cleanGuard,
			want:  AutoHandoffNoticeClear,
		},
		{
			name:  "no threshold clears notice",
			eval:  AutoHandoffTriggerEval{SkipReason: "no_threshold"},
			guard: cleanGuard,
			want:  AutoHandoffNoticeClear,
		},
		{
			name:  "invalid metric leaves notice untouched",
			eval:  AutoHandoffTriggerEval{SkipReason: "invalid_metric", EffectiveThreshold: 160000},
			guard: cleanGuard,
			want:  AutoHandoffNoticeNone,
		},
		{
			name:  "eligible trigger leaves notice for RequestHandoff to clear",
			eval:  AutoHandoffTriggerEval{Eligible: true, EffectiveThreshold: 160000},
			guard: cleanGuard,
			want:  AutoHandoffNoticeNone,
		},
		{
			name:  "externally started session gets no notice",
			eval:  inTurnEval,
			guard: AutoHandoffGuard{LaunchedByAgora: false, OwnerUserID: 1},
			want:  AutoHandoffNoticeNone,
		},
		{
			name:  "tripped breaker gets no notice",
			eval:  inTurnEval,
			guard: AutoHandoffGuard{LaunchedByAgora: true, OwnerUserID: 1, AbandonedCount: AutoHandoffMaxAbandons},
			want:  AutoHandoffNoticeNone,
		},
		{
			name:       "cooldown blocks notice",
			eval:       inTurnEval,
			guard:      cleanGuard,
			onCooldown: true,
			want:       AutoHandoffNoticeNone,
		},
		{
			name:              "refusal cooldown blocks notice",
			eval:              inTurnEval,
			guard:             cleanGuard,
			onRefusalCooldown: true,
			want:              AutoHandoffNoticeNone,
		},
		{
			name:              "post-return guard blocks notice",
			eval:              inTurnEval,
			guard:             cleanGuard,
			postReturnBlocked: true,
			want:              AutoHandoffNoticeNone,
		},
		{
			name:  "active handoff clears stale notice",
			eval:  inTurnEval,
			guard: AutoHandoffGuard{LaunchedByAgora: true, OwnerUserID: 1, HasActiveHandoff: true},
			want:  AutoHandoffNoticeClear,
		},
		{
			name:  "already relayed clears stale notice",
			eval:  inTurnEval,
			guard: AutoHandoffGuard{LaunchedByAgora: true, OwnerUserID: 1, AlreadyRelayed: true},
			want:  AutoHandoffNoticeClear,
		},
		{
			name:  "ended session clears stale notice",
			eval:  inTurnEval,
			guard: AutoHandoffGuard{LaunchedByAgora: true, OwnerUserID: 1, SessionEnded: true},
			want:  AutoHandoffNoticeClear,
		},
		{
			name:  "pending terminate clears stale notice",
			eval:  inTurnEval,
			guard: AutoHandoffGuard{LaunchedByAgora: true, OwnerUserID: 1, HasPendingTerminate: true},
			want:  AutoHandoffNoticeClear,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DecideAutoHandoffNotice(tc.eval, tc.guard, tc.onCooldown, tc.onRefusalCooldown, tc.postReturnBlocked, now)
			if got != tc.want {
				t.Fatalf("DecideAutoHandoffNotice = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHandoffAutoInTurnNoticeAndThresholdsUnchanged(t *testing.T) {
	line := HandoffAutoInTurnNotice(170000, 160000)
	for _, want := range []string{"170 k", "160 k", "No deadline yet", "odea help handoff-note", "odea handoff-note"} {
		if !strings.Contains(line, want) {
			t.Fatalf("HandoffAutoInTurnNotice missing %q: %q", want, line)
		}
	}
	if utf8.RuneCountInString(line) > HandoffBreadcrumbMax {
		t.Fatalf("notice exceeds %d runes: %q", HandoffBreadcrumbMax, line)
	}
	if DefaultAutoSuccessorThreshold != 300000 {
		t.Fatalf("DefaultAutoSuccessorThreshold = %d, want 300000", DefaultAutoSuccessorThreshold)
	}
	if AutoHandoffInTurnFactor != 1.30 {
		t.Fatalf("AutoHandoffInTurnFactor = %v, want 1.30", AutoHandoffInTurnFactor)
	}
}
