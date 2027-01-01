package domain

import (
	"errors"
	"reflect"
	"testing"
)

func TestCheckHandoffReason(t *testing.T) {
	agent := Actor{Kind: ActorSession, SessionID: 7}
	err := CheckHandoffReason(agent, "abcde", "", "", "high", "", 0, "  ")
	var refusal *Refusal
	if !errors.As(err, &refusal) || refusal.Status != 409 {
		t.Fatalf("no reason: want a 409, got %v", err)
	}
	if want := `Run: odea handoff abcde --effort high --reason "why, in a few words"`; refusal.WhatToDo != want {
		t.Errorf("what_to_do = %q, want %q", refusal.WhatToDo, want)
	}
	if err := CheckHandoffReason(agent, "abcde", "", "", "", "", 0, "context full"); err != nil {
		t.Errorf("with a reason: %v", err)
	}
	if err := CheckHandoffReason(Actor{Kind: ActorOperator}, "abcde", "", "", "", "", 0, ""); err != nil {
		t.Errorf("the human needs no reason: %v", err)
	}
}

func TestHandoffEventData(t *testing.T) {
	own, other := int64(7), int64(8)
	ctxUsed, threshold := 505000, 500000
	medium := HandoffSetup{Tool: "claude-code", Model: "claude-opus-5-5", Effort: "medium"}
	high := HandoffSetup{Tool: "claude-code", Model: "claude-opus-5-5", Effort: "high"}
	base := func(d HandoffDetail, trigger string) HandoffDetail {
		d.HandoffID, d.PredecessorSessionID, d.Trigger = 3, 7, trigger
		return d
	}
	cases := []struct {
		name   string
		h      Handoff
		after  HandoffSetup
		credit bool
		want   HandoffDetail
	}{
		{"asked by the session itself",
			Handoff{ID: 3, SessionID: 7, TriggerKind: "manual", RequesterKind: "agent", RequesterSessionID: &own, Reason: "a harder\ntask"}, high, false,
			base(HandoffDetail{RequestedBy: "agent", Reason: "a harder task",
				Changes: map[string][2]string{"effort": {"medium", "high"}}}, "manual")},
		{"asked by another session",
			Handoff{ID: 3, SessionID: 7, TriggerKind: "manual", RequesterKind: "agent", RequesterSessionID: &other, Reason: "x"}, medium, false,
			base(HandoffDetail{RequestedBy: "agent", Requester: "someone", Reason: "x"}, "manual")},
		{"asked by the human",
			Handoff{ID: 3, SessionID: 7, TriggerKind: "manual", RequesterKind: "human"}, medium, false,
			base(HandoffDetail{RequestedBy: "human", Requester: "someone"}, "manual")},
		{"automatic",
			Handoff{ID: 3, SessionID: 7, TriggerKind: "auto", RequesterKind: "operator", Reason: "server text", TriggerContext: &ctxUsed, TriggerThreshold: &threshold}, medium, false,
			base(HandoffDetail{Context: &ctxUsed, Threshold: &threshold}, "auto")},
		{"account switch",
			Handoff{ID: 3, SessionID: 7, TriggerKind: "auto", RequesterKind: "operator", Reason: "server text"}, HandoffSetup{Tool: "gemini"}, true,
			base(HandoffDetail{AccountSwitch: true,
				Changes: map[string][2]string{"tool": {"claude-code", "gemini"}}}, "auto")},
	}
	for _, c := range cases {
		if got := HandoffEventData(c.h, "someone", medium, c.after, c.credit); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got  %+v\n want %+v", c.name, got, c.want)
		}
	}
}

func sharedLine(t *testing.T, ev InvitedEvent) (string, InvitedEvent, map[string]any) {
	t.Helper()
	content, shared := SharedHandoffLine(encodedLine(t, ev))
	return content, shared, encodedMap(t, shared)
}

func TestSharedHandoffLineKeepsOnlyTheSessions(t *testing.T) {
	two := 2
	content, shared, served := sharedLine(t, InvitedEvent{Actor: AgentEventActor("boss@m"), Cause: InviteCauseHandoff, Handoff: &HandoffDetail{
		HandoffID: 3, Predecessor: "a@m#abcde", Successor: "a@m#fghij", PredecessorSessionID: 7, SuccessorSessionID: 8,
		Trigger: "manual", RequestedBy: "human", Requester: "someone", Reason: "private", Context: &two, Threshold: &two,
		Changes: map[string][2]string{"model": {"x", "y"}},
	}})
	want := InvitedEvent{Actor: EventActor{Kind: EventActorSystem}, Cause: InviteCauseHandoff, Handoff: &HandoffDetail{
		Predecessor: "a@m#abcde", Successor: "a@m#fghij", PredecessorSessionID: 7, SuccessorSessionID: 8,
	}}
	if !reflect.DeepEqual(shared, want) {
		t.Errorf("got %+v, want %+v", shared, want)
	}
	if content != "handoff: a@m#abcde handed over to a@m#fghij" {
		t.Errorf("content = %q", content)
	}
	if _, ok := served["actor"]; !ok || served["cause"] != "handoff" {
		t.Errorf("required keys missing: %v", served)
	}
	if actor, _ := served["actor"].(map[string]any); actor["name"] != nil {
		t.Errorf("the system actor is named: %v", actor)
	}
}

func TestHandoffLineAbandonedKeepsHandoffNumber(t *testing.T) {
	got := HandoffLineAbandoned(5, "credit exhausted")
	want := "Handoff #5 abandoned: credit exhausted. You stay in place: continue your work."
	if got != want {
		t.Errorf("HandoffLineAbandoned = %q, want %q", got, want)
	}
}

func TestSharedHandoffLineLifecycleStages(t *testing.T) {
	c1, s1, _ := sharedLine(t, InvitedEvent{Cause: InviteCauseHandoff, Handoff: &HandoffDetail{
		Stage: HandoffLineStageNoteDeposited, Hibernated: true, HandoffID: 9,
		Predecessor: "a@m#Worker", PredecessorSessionID: 7, Reason: "private",
	}})
	want1 := &HandoffDetail{Stage: HandoffLineStageNoteDeposited, Hibernated: true, Predecessor: "a@m#Worker", PredecessorSessionID: 7}
	if !reflect.DeepEqual(s1.Handoff, want1) {
		t.Errorf("note_deposited shared = %+v, want %+v", s1.Handoff, want1)
	}
	if c1 != "handoff: a@m#Worker deposited its handoff note (automatic warm hibernation, woken automatically by the next message)" {
		t.Errorf("note_deposited content = %q", c1)
	}

	c2, s2, _ := sharedLine(t, InvitedEvent{Cause: InviteCauseHandoff, Handoff: &HandoffDetail{
		Stage: HandoffLineStageLaunchRequested, HandoffID: 9, Predecessor: "a@m#Worker", PredecessorSessionID: 7,
		ActionID: 42, Reason: "private",
	}})
	want2 := &HandoffDetail{Stage: HandoffLineStageLaunchRequested, Predecessor: "a@m#Worker", PredecessorSessionID: 7}
	if !reflect.DeepEqual(s2.Handoff, want2) {
		t.Errorf("launch_requested shared = %+v, want %+v", s2.Handoff, want2)
	}
	if c2 != "handoff: successor launched for a@m#Worker" {
		t.Errorf("launch_requested content = %q", c2)
	}
}

func TestAnAddedHandoffLineIsOnlyItself(t *testing.T) {
	waiting, cancelled := HandoffLineStageSuccessorWaiting, HandoffLineStageSuccessorCancelled
	for _, tc := range []struct {
		posted, stored string
		isSame         bool
	}{
		{HandoffLineStageLaunchRequested, HandoffLineStageNoteDeposited, true},
		{"", HandoffLineStageLaunchRequested, true},
		{HandoffLineStageLaunchRequested, waiting, false},
		{waiting, HandoffLineStageNoteDeposited, false},
		{waiting, waiting, true},
		{cancelled, waiting, false},
	} {
		if IsSameHandoffLine(tc.posted, tc.stored) != tc.isSame {
			t.Errorf("%q over %q: want same %v", tc.posted, tc.stored, tc.isSame)
		}
	}
}
