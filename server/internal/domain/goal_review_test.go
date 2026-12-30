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
	for _, tc := range []struct {
		kind, author string
		want         bool
	}{
		{MessageKindMessage, "human", true},
		{MessageKindMessage, "gateway", true},
		{MessageKindMessage, "claude-code", false},
		{MessageKindMessage, "", false},
		{MessageKindRequest, "human", false},
		{MessageKindRequest, "gateway", false},
	} {
		if got := AnswersHuman(tc.kind, tc.author); got != tc.want {
			t.Errorf("AnswersHuman(%s, %q) = %v, want %v", tc.kind, tc.author, got, tc.want)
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
