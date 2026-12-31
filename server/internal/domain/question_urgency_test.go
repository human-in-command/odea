package domain

import (
	"errors"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestParseQuestionExpiresInBounds(t *testing.T) {
	t.Parallel()
	valid := map[string]time.Duration{"": 0, "2m": 2 * time.Minute, "5m": 5 * time.Minute, "60m": time.Hour}
	for raw, want := range valid {
		got, err := ParseQuestionExpiresIn(raw)
		if err != nil || got != want {
			t.Fatalf("ParseQuestionExpiresIn(%q) = %v, %v; want %v", raw, got, err, want)
		}
	}
	for _, raw := range []string{"1m", "61m", "90s", "2m30s", "1h1m", "abc", "0m"} {
		if _, err := ParseQuestionExpiresIn(raw); err == nil {
			t.Fatalf("ParseQuestionExpiresIn(%q) accepted, want invalid_field", raw)
		}
	}
}

func TestValidateQuestionTimingCompatibility(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name                       string
		urgency, expires           string
		question, toHuman, wantErr bool
		wantTimed                  bool
	}{
		{name: "plain question", question: true, toHuman: true},
		{name: "timed normal", urgency: "normal", expires: "5m", question: true, toHuman: true, wantTimed: true},
		{name: "timed blocking", urgency: "blocking", expires: "5m", question: true, toHuman: true, wantTimed: true},
		{name: "background no expiry", urgency: "background", question: true, toHuman: true},
		{name: "background with expiry", urgency: "background", expires: "5m", question: true, toHuman: true, wantErr: true},
		{name: "unknown urgency", urgency: "urgent", question: true, toHuman: true, wantErr: true},
		{name: "urgency without question", urgency: "blocking", toHuman: true, wantErr: true},
		{name: "expiry without question", expires: "5m", toHuman: true, wantErr: true},
		{name: "expiry without human", expires: "5m", question: true, wantErr: true},
	}
	for _, tc := range cases {
		timing, err := ValidateQuestionTiming(tc.urgency, tc.expires, tc.question, tc.toHuman)
		if (err != nil) != tc.wantErr {
			t.Fatalf("%s: err = %v, wantErr %v", tc.name, err, tc.wantErr)
		}
		if err == nil && timing.Timed != tc.wantTimed {
			t.Fatalf("%s: Timed = %v, want %v", tc.name, timing.Timed, tc.wantTimed)
		}
	}
}

func TestEvaluateQuestionUrgencyRules(t *testing.T) {
	t.Parallel()
	timed := QuestionTiming{Urgency: apiv3.QuestionUrgencyNormal, ExpiresIn: 5 * time.Minute, Timed: true}
	blocking := QuestionTiming{Urgency: apiv3.QuestionUrgencyBlocking}
	plain := QuestionTiming{Urgency: apiv3.QuestionUrgencyNormal}
	cases := []struct {
		name   string
		timing QuestionTiming
		counts QuestionOpenCounts
		code   apiv3.RefusalCode
	}{
		{name: "free session", timing: timed},
		{name: "budget reached", timing: timed, counts: QuestionOpenCounts{ExpiredInWindow: 3}, code: apiv3.CodeTimedBudgetExceeded},
		{name: "session timed open", timing: timed, counts: QuestionOpenCounts{TimedInSession: 1, FirstTimedInSession: 7}, code: apiv3.CodeTimedQuestionOpen},
		{name: "thread timed full", timing: timed, counts: QuestionOpenCounts{TimedInThread: 2, FirstTimedInThread: 9}, code: apiv3.CodeTimedQuestionOpen},
		{name: "blocking open", timing: blocking, counts: QuestionOpenCounts{BlockingInSession: 1, FirstBlockingInSession: 4}, code: apiv3.CodeBlockingQuestionOpen},
		{name: "open timed does not block plain", timing: plain, counts: QuestionOpenCounts{TimedInSession: 1, TimedInThread: 2, ExpiredInWindow: 5}},
		{name: "one thread timed is allowed", timing: timed, counts: QuestionOpenCounts{TimedInThread: 1}},
	}
	for _, tc := range cases {
		err := EvaluateQuestionUrgency(tc.timing, tc.counts)
		if tc.code == "" {
			if err != nil {
				t.Fatalf("%s: unexpected refusal %v", tc.name, err)
			}
			continue
		}
		var refusal *Refusal
		if !errors.As(err, &refusal) || refusal.Code != tc.code {
			t.Fatalf("%s: err = %v, want code %q", tc.name, err, tc.code)
		}
		if refusal.WhatToDo == "" || refusal.Why == "" {
			t.Fatalf("%s: refusal lacks why or what_to_do: %+v", tc.name, refusal)
		}
	}
}
