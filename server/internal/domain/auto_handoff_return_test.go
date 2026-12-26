package domain

import (
	"testing"
	"time"
)

func TestEvaluateHandoffReturnCooldown(t *testing.T) {
	base := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	retAt := base.Add(2 * time.Minute)
	guardEnd := retAt.Add(HandoffAfterReturn)

	cases := []struct {
		name       string
		in         HandoffReturnCooldownInput
		wantActive bool
		wantUntil  time.Time
	}{
		{
			name: "no handoff timestamps",
			in: HandoffReturnCooldownInput{
				Now: base.Add(5 * time.Minute),
			},
			wantActive: false,
		},
		{
			name: "light start then filled before 30m",
			in: HandoffReturnCooldownInput{
				ReturnedAt:       &retAt,
				DoneAt:           &base,
				MinContextUsed:   intPtr(30000),
				TriggerContext:   intPtr(165000),
				TriggerThreshold: intPtr(160000),
				Now:              retAt.Add(12 * time.Minute),
			},
			wantActive: false,
			wantUntil:  guardEnd,
		},
		{
			name: "exactly at 50pct light-start boundary then filled before 30m",
			in: HandoffReturnCooldownInput{
				ReturnedAt:       &retAt,
				DoneAt:           &base,
				MinContextUsed:   intPtr(80000),
				TriggerContext:   intPtr(160000),
				TriggerThreshold: intPtr(160000),
				Now:              retAt.Add(10 * time.Minute),
			},
			wantActive: false,
			wantUntil:  guardEnd,
		},
		{
			name: "light start before returnedAt uses doneAt and still releases",
			in: HandoffReturnCooldownInput{
				DoneAt:           &base,
				MinContextUsed:   intPtr(20000),
				TriggerContext:   intPtr(310000),
				TriggerThreshold: intPtr(300000),
				Now:              base.Add(8 * time.Minute),
			},
			wantActive: false,
			wantUntil:  base.Add(HandoffAfterReturn),
		},
		{
			name: "start close to threshold stays blocked before 30m",
			in: HandoffReturnCooldownInput{
				ReturnedAt:       &retAt,
				DoneAt:           &base,
				MinContextUsed:   intPtr(130000),
				TriggerContext:   intPtr(165000),
				TriggerThreshold: intPtr(160000),
				Now:              retAt.Add(20 * time.Minute),
			},
			wantActive: true,
			wantUntil:  guardEnd,
		},
		{
			name: "first reading already above threshold stays blocked",
			in: HandoffReturnCooldownInput{
				ReturnedAt:       &retAt,
				DoneAt:           &base,
				MinContextUsed:   intPtr(165000),
				TriggerContext:   intPtr(165000),
				TriggerThreshold: intPtr(160000),
				Now:              retAt.Add(5 * time.Minute),
			},
			wantActive: true,
			wantUntil:  guardEnd,
		},
		{
			name: "unknown baseline context stays blocked before 30m",
			in: HandoffReturnCooldownInput{
				ReturnedAt:       &retAt,
				DoneAt:           &base,
				TriggerContext:   intPtr(165000),
				TriggerThreshold: intPtr(160000),
				Now:              retAt.Add(15 * time.Minute),
			},
			wantActive: true,
			wantUntil:  guardEnd,
		},
		{
			name: "manual auto-trigger without threshold stays blocked before 30m",
			in: HandoffReturnCooldownInput{
				ReturnedAt:     &retAt,
				DoneAt:         &base,
				MinContextUsed: intPtr(20000),
				Now:            retAt.Add(15 * time.Minute),
			},
			wantActive: true,
			wantUntil:  guardEnd,
		},
		{
			name: "close-to-threshold releases right when guard ends at 30m",
			in: HandoffReturnCooldownInput{
				ReturnedAt:       &retAt,
				DoneAt:           &base,
				MinContextUsed:   intPtr(140000),
				TriggerContext:   intPtr(165000),
				TriggerThreshold: intPtr(160000),
				Now:              guardEnd,
			},
			wantActive: false,
			wantUntil:  guardEnd,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := EvaluateHandoffReturnCooldown(tc.in)
			if got.Active != tc.wantActive || !got.Until.Equal(tc.wantUntil) {
				t.Fatalf("EvaluateHandoffReturnCooldown = %+v, want {Active:%v Until:%v}", got, tc.wantActive, tc.wantUntil)
			}
		})
	}
}

func TestAutoHandoffRefusalUntil(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 22, 0, 0, time.UTC)
	base := 15 * time.Minute

	guardSoon := now.Add(8 * time.Minute)
	if got := AutoHandoffRefusalUntil(now, base, &guardSoon); !got.Equal(guardSoon) {
		t.Fatalf("AutoHandoffRefusalUntil(soon) = %v, want %v", got, guardSoon)
	}

	guardLater := now.Add(20 * time.Minute)
	wantDefault := now.Add(base)
	if got := AutoHandoffRefusalUntil(now, base, &guardLater); !got.Equal(wantDefault) {
		t.Fatalf("AutoHandoffRefusalUntil(later) = %v, want %v", got, wantDefault)
	}

	if got := AutoHandoffRefusalUntil(now, base, nil); !got.Equal(wantDefault) {
		t.Fatalf("AutoHandoffRefusalUntil(nil) = %v, want %v", got, wantDefault)
	}
}

func TestSessionMetricFillCandidate(t *testing.T) {
	if got := SessionMetricFillCandidate(SessionMetricRecord{ContextUsed: intPtr(25000), Nature: "fill", MetricState: "ok"}); got == nil || *got != 25000 {
		t.Fatalf("expected 25000 for valid fill, got %v", got)
	}
	if got := SessionMetricFillCandidate(SessionMetricRecord{ContextUsed: intPtr(0)}); got == nil || *got != 0 {
		t.Fatalf("expected 0 for empty nature/state, got %v", got)
	}
	if got := SessionMetricFillCandidate(SessionMetricRecord{ContextUsed: intPtr(1000), Nature: "cumulative", MetricState: "ok"}); got != nil {
		t.Fatalf("expected nil for cumulative, got %v", *got)
	}
	if got := SessionMetricFillCandidate(SessionMetricRecord{ContextUsed: intPtr(1000), Nature: "fill", MetricState: "failed"}); got != nil {
		t.Fatalf("expected nil for failed, got %v", *got)
	}
	if got := SessionMetricFillCandidate(SessionMetricRecord{ContextUsed: nil, Nature: "fill", MetricState: "ok"}); got != nil {
		t.Fatalf("expected nil for nil context, got %v", *got)
	}
	if got := SessionMetricFillCandidate(SessionMetricRecord{ContextUsed: intPtr(-1), Nature: "fill", MetricState: "ok"}); got != nil {
		t.Fatalf("expected nil for negative context, got %v", *got)
	}
}
