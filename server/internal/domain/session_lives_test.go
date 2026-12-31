package domain

import (
	"reflect"
	"testing"
	"time"
)

func TestBuildSessionLives(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)
	slept, woken, ended := start.Add(time.Hour), start.Add(2*time.Hour), start.Add(3*time.Hour)
	handoff := func(trigger HandoffTrigger, state HandoffState, successor string) []LifeHandoff {
		step := LifeHandoff{SessionID: 1, Trigger: trigger, State: state, DepositedAt: &slept, SuccessorCode: successor}
		if state == HandoffStateDone {
			step.DoneAt = &woken
		}
		if successor != "" {
			step.SuccessorID = 2
		}
		return []LifeHandoff{step}
	}
	resume := []LifeResume{{SessionID: 1, Code: "next1", StartedAt: woken, ID: 2}}

	for _, tc := range []struct {
		name     string
		ended    *time.Time
		handoffs []LifeHandoff
		resumes  []LifeResume
		want     SessionLife
	}{
		{name: "live", want: SessionLife{}},
		{name: "plain end", ended: &ended, want: SessionLife{EndedAt: &ended}},
		{name: "handoff", ended: &ended, handoffs: handoff(HandoffTriggerAuto, HandoffStateDone, "next1"), resumes: resume,
			want: SessionLife{EndedAt: &ended, SuccessorCode: "next1", Succession: SessionSuccessionHandoff}},
		{name: "hibernation in progress", ended: &ended, handoffs: handoff(HandoffTriggerHibernate, HandoffStateHibernated, ""),
			want: SessionLife{EndedAt: &ended, HibernatedAt: &slept}},
		{name: "wake-up being launched", ended: &ended, handoffs: handoff(HandoffTriggerHibernate, HandoffStateLaunch, ""),
			want: SessionLife{EndedAt: &ended, HibernatedAt: &slept}},
		{name: "hibernation then wake-up", ended: &ended, handoffs: handoff(HandoffTriggerHibernate, HandoffStateDone, "next1"), resumes: resume,
			want: SessionLife{EndedAt: &ended, SuccessorCode: "next1", Succession: SessionSuccessionHibernation, HibernatedAt: &slept, WokenAt: &woken}},
		{name: "hibernation then resume by hand", ended: &ended, handoffs: handoff(HandoffTriggerHibernate, HandoffStateHibernated, ""), resumes: resume,
			want: SessionLife{EndedAt: &ended, SuccessorCode: "next1", Succession: SessionSuccessionHibernation, HibernatedAt: &slept, WokenAt: &woken}},
		{name: "abandoned handoff", handoffs: handoff(HandoffTriggerManual, HandoffStateAbandoned, "late1"), want: SessionLife{}},
		{name: "abandoned hibernation", ended: &ended, handoffs: handoff(HandoffTriggerHibernate, HandoffStateAbandoned, ""),
			want: SessionLife{EndedAt: &ended}},
		{name: "resume without handoff", ended: &ended, resumes: resume, want: SessionLife{EndedAt: &ended, SuccessorCode: "next1"}},
		{name: "successor not the viewer's", handoffs: handoff(HandoffTriggerManual, HandoffStateDone, ""), want: SessionLife{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sessions := []LifeSession{{ID: 1, Code: "first", StartedAt: start, EndedAt: tc.ended}}
			got := BuildSessionLives(sessions, tc.handoffs, tc.resumes, nil)
			tc.want.ID, tc.want.Code, tc.want.StartedAt = 1, "first", start
			if tc.want.SuccessorCode != "" {
				tc.want.SuccessorID = 2
			}
			if !reflect.DeepEqual(got, []SessionLife{tc.want}) {
				t.Fatalf("lives = %+v, want %+v", got, tc.want)
			}
		})
	}
}
