package domain

import (
	"testing"
	"time"
)

func TestAutoHandoffPaceWaits(t *testing.T) {
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time {
		at := now.Add(-d)
		return &at
	}
	cases := []struct {
		name string
		last *time.Time
		want bool
	}{
		{"owner with no automatic handoff", nil, false},
		{"last handoff just now", ago(0), true},
		{"last handoff 30 seconds ago", ago(30 * time.Second), true},
		{"last handoff exactly one interval ago", ago(AutoHandoffPaceInterval), false},
		{"last handoff two minutes ago", ago(2 * time.Minute), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := AutoHandoffPaceWaits(tc.last, now); got != tc.want {
				t.Fatalf("AutoHandoffPaceWaits = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAutoHandoffPaceIntervalFollowsTheNumberPerMinute(t *testing.T) {
	if AutoHandoffPaceInterval*AutoHandoffsPerOwnerPerMinute != time.Minute {
		t.Fatalf("interval %v times %d per minute must be one minute", AutoHandoffPaceInterval, AutoHandoffsPerOwnerPerMinute)
	}
}

func TestEvaluateAutoHandoffTrigger(t *testing.T) {
	intPtr := func(v int) *int { return &v }
	max200k := intPtr(200000)

	cases := []struct {
		name      string
		in        AutoHandoffTriggerInput
		wantElig  bool
		wantSkip  string
		wantThres int
	}{
		{
			name:      "disabled",
			in:        AutoHandoffTriggerInput{Enabled: false, GlobalThreshold: 300000, ContextUsed: intPtr(170000), ContextMax: max200k},
			wantElig:  false,
			wantSkip:  "disabled",
			wantThres: 160000,
		},
		{
			name:      "under effective threshold",
			in:        AutoHandoffTriggerInput{Enabled: true, GlobalThreshold: 300000, ContextUsed: intPtr(159999), ContextMax: max200k, Nature: "fill", MetricState: "ok"},
			wantElig:  false,
			wantSkip:  "under_threshold",
			wantThres: 160000,
		},
		{
			name:      "at effective threshold and idle",
			in:        AutoHandoffTriggerInput{Enabled: true, GlobalThreshold: 300000, ContextUsed: intPtr(160000), ContextMax: max200k, Nature: "fill", MetricState: "ok", InTurn: false},
			wantElig:  true,
			wantThres: 160000,
		},
		{
			name:      "in turn below emergency cap is skipped",
			in:        AutoHandoffTriggerInput{Enabled: true, GlobalThreshold: 300000, ContextUsed: intPtr(180000), ContextMax: max200k, Nature: "fill", MetricState: "ok", InTurn: true},
			wantElig:  false,
			wantSkip:  "in_turn",
			wantThres: 160000,
		},
		{
			name:      "in turn above emergency cap triggers",
			in:        AutoHandoffTriggerInput{Enabled: true, GlobalThreshold: 300000, ContextUsed: intPtr(191000), ContextMax: max200k, Nature: "fill", MetricState: "ok", InTurn: true},
			wantElig:  true,
			wantThres: 160000,
		},
		{
			name:      "cumulative metric ignored",
			in:        AutoHandoffTriggerInput{Enabled: true, GlobalThreshold: 300000, ContextUsed: intPtr(170000), ContextMax: max200k, Nature: "cumulative", MetricState: "ok"},
			wantElig:  false,
			wantSkip:  "invalid_metric",
			wantThres: 160000,
		},
		{
			name:      "failed metric ignored",
			in:        AutoHandoffTriggerInput{Enabled: true, GlobalThreshold: 300000, ContextUsed: intPtr(170000), ContextMax: max200k, Nature: "fill", MetricState: "failed"},
			wantElig:  false,
			wantSkip:  "invalid_metric",
			wantThres: 160000,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := EvaluateAutoHandoffTrigger(tc.in)
			if got.Eligible != tc.wantElig || got.SkipReason != tc.wantSkip || got.EffectiveThreshold != tc.wantThres {
				t.Fatalf("EvaluateAutoHandoffTrigger = %+v, want {Eligible:%v SkipReason:%q EffectiveThreshold:%d}",
					got, tc.wantElig, tc.wantSkip, tc.wantThres)
			}
		})
	}
}

func TestSessionPresenceIsInTurn(t *testing.T) {
	bTrue, bFalse := true, false
	if SessionPresenceIsInTurn(&bFalse, "idle", "alive_idle") {
		t.Fatal("idle presence must not be in turn")
	}
	if !SessionPresenceIsInTurn(&bTrue, "idle", "alive_idle") {
		t.Fatal("in_turn=true must be in turn")
	}
	if !SessionPresenceIsInTurn(&bFalse, "working", "alive_idle") {
		t.Fatal("working activity must be in turn")
	}
	if !SessionPresenceIsInTurn(nil, "", "alive_busy") {
		t.Fatal("alive_busy pulse must be in turn")
	}
}

func TestAutoHandoffSessionBlocked(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	base := AutoHandoffGuard{LaunchedByAgora: true, OwnerUserID: 1}
	if AutoHandoffSessionBlocked(base, false, false, now) {
		t.Fatal("clean launched session must not be blocked")
	}
	ended := base
	ended.SessionEnded = true
	if !AutoHandoffSessionBlocked(ended, false, false, now) {
		t.Fatal("ended session must be blocked")
	}
	if !AutoHandoffSessionBlocked(base, true, false, now) {
		t.Fatal("cooldown session must be blocked")
	}
	if !AutoHandoffSessionBlocked(base, false, true, now) {
		t.Fatal("refusal cooldown session must be blocked")
	}
}
