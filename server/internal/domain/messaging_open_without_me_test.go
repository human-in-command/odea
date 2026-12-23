package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func TestValidateOpenWithoutMe(t *testing.T) {
	cases := []struct {
		name      string
		withoutMe bool
		others    int
		refused   bool
	}{
		{"creator enters, one other is enough for the creation rule", false, 1, false},
		{"creator enters, none is checked here", false, 0, false},
		{"without me, one other is refused", true, 1, true},
		{"without me, none is refused", true, 0, true},
		{"without me, two others are accepted", true, 2, false},
		{"without me, more than two are accepted", true, 5, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ref := ValidateOpenWithoutMe(tc.withoutMe, tc.others)
			if (ref != nil) != tc.refused {
				t.Fatalf("ValidateOpenWithoutMe(%v, %d) refused=%v, want %v", tc.withoutMe, tc.others, ref != nil, tc.refused)
			}
			if ref != nil && ref.Code != apiv3.CodeNotEnoughParticipants {
				t.Fatalf("refusal code = %q, want %q", ref.Code, apiv3.CodeNotEnoughParticipants)
			}
		})
	}
}

func TestCreatorMayCloseWithoutEntering(t *testing.T) {
	const agent int64 = 7
	sessA, sessB := int64(11), int64(12)
	withSession := Thread{CreatedBy: agent, CreatedSession: &sessA}
	withoutSession := Thread{CreatedBy: agent}
	otherAgent := Thread{CreatedBy: 8, CreatedSession: &sessA}

	cases := []struct {
		name     string
		thread   Thread
		agentID  int64
		session  *int64
		opened   bool
		expected bool
	}{
		{"creating session, opened without it", withSession, agent, &sessA, true, true},
		{"another session of the creating agent", withSession, agent, &sessB, true, false},
		{"creating agent without a session, any session", withoutSession, agent, &sessB, true, true},
		{"creating agent without a session, no session given", withoutSession, agent, nil, true, true},
		{"creating session with no session given", withSession, agent, nil, true, false},
		{"not the creating agent", otherAgent, agent, &sessA, true, false},
		{"opened with its creator: no close right by this rule", withSession, agent, &sessA, false, false},
		{"no agent (operator): this rule does not apply", withSession, 0, nil, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CreatorMayCloseWithoutEntering(tc.thread, tc.agentID, tc.session, tc.opened); got != tc.expected {
				t.Fatalf("CreatorMayCloseWithoutEntering = %v, want %v", got, tc.expected)
			}
		})
	}
}
