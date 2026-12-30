package domain

import (
	"strings"
	"testing"
	"time"
)

func TestGoalReviewRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		reminded, refuseAt int
		want               bool
	}{
		{9, DefaultGoalReviewRefuseAt, false},
		{10, DefaultGoalReviewRefuseAt, true},
		{11, DefaultGoalReviewRefuseAt, true},
		{50, 0, false},
	} {
		if got := GoalReviewRefused(tc.reminded, tc.refuseAt); got != tc.want {
			t.Errorf("GoalReviewRefused(%d, %d) = %v, want %v", tc.reminded, tc.refuseAt, got, tc.want)
		}
	}
}

func TestAnswersHuman(t *testing.T) {
	t.Parallel()
	parts := []ThreadParticipant{{AgentID: 1, AgentType: "human"}, {AgentID: 2, AgentType: "claude-code"}, {AgentID: 3, AgentType: "gateway"}}
	human, agent, guest, unknown := int64(1), int64(2), int64(3), int64(4)
	for _, tc := range []struct {
		name      string
		parent    *int64
		kind      string
		defaulted bool
		want      bool
	}{
		{"message to a human", &human, MessageKindMessage, false, true},
		{"message to a guest", &guest, MessageKindMessage, false, true},
		{"default reply to a human", &human, MessageKindMessage, true, true},
		{"chosen request reply to a human", &human, MessageKindRequest, false, true},
		{"default request reply to a human", &human, MessageKindRequest, true, false},
		{"message to an agent", &agent, MessageKindMessage, false, false},
		{"parent outside the thread", &unknown, MessageKindMessage, false, false},
		{"parent without author", nil, MessageKindMessage, false, false},
	} {
		if got := AnswersHuman(parts, tc.parent, tc.kind, tc.defaulted); got != tc.want {
			t.Errorf("%s: AnswersHuman = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestGoalReviewRequired(t *testing.T) {
	t.Parallel()
	err := GoalReviewRequired(7, "Ship the importer", time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), 10)
	status, env := ToErrorResponse(err)
	if status != 409 || env.Error != "goal_review_required" || !IsConductGuardrailCode(env.Error) {
		t.Fatalf("status = %d, code = %s", status, env.Error)
	}
	for _, want := range []string{`"Ship the importer"`, "2026-12-01"} {
		if !strings.Contains(env.Why, want) {
			t.Errorf("why lacks %s: %s", want, env.Why)
		}
	}
	for _, want := range []string{`odea goal 7 "<stable deliverable or scope>"`, "odea goal 7 --confirm"} {
		if !strings.Contains(env.WhatToDo, want) {
			t.Errorf("what_to_do lacks %s: %s", want, env.WhatToDo)
		}
	}
}
