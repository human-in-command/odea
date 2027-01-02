package operations

import (
	"errors"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/connector/internal/pyjson"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

func TestRequestOpenInvitePrintSessionRedirect(t *testing.T) {
	redirects := []apiv3.SessionRedirect{{FromCode: "old1", ToCode: "new2"}}

	t.Run("request", func(t *testing.T) {
		msg := apiv3.Message{ID: 10, ThreadID: 88, Kind: "request", Content: "hello"}
		g, _ := fakeOperations(v3fake.JSON(apiv3.PostMessageResponse{
			Message:          msg,
			SessionRedirects: redirects,
		}), nil)
		body := "please check"
		out, err := g.commonRequest(A{"thread": grammar.Str("88")}, &body, []string{"worker@box#old1"}, false)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.Text, "#old1 -> #new2") {
			t.Errorf("request output missing redirect: %q", out.Text)
		}
	})

	t.Run("open", func(t *testing.T) {
		g, _ := fakeOperations(v3fake.JSON(apiv3.Thread{
			ID:               88,
			Subject:          "Topic",
			SessionRedirects: redirects,
		}), nil)
		out, err := g.open(A{
			"subject": grammar.Str("Topic"),
			"with":    grammar.StrList("worker@box#old1"),
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.Text, "#old1 -> #new2") {
			t.Errorf("open output missing redirect: %q", out.Text)
		}
	})

	t.Run("invite", func(t *testing.T) {
		g, _ := fakeOperations(v3fake.JSON(apiv3.InviteAddedResponse{
			Added:            true,
			ThreadID:         88,
			Participant:      apiv3.Participant{Name: "worker", Machine: ptrStr("box"), SessionCode: ptrStr("new2")},
			SessionRedirects: redirects,
		}), nil)
		out, err := g.invite(A{
			"thread":    grammar.Str("88"),
			"addresses": grammar.StrList("worker@box#old1"),
			"because":   grammar.Str("follow up"),
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.Text, "#old1 -> #new2") {
			t.Errorf("invite output missing redirect: %q", out.Text)
		}
	})
}

func ptrStr(s string) *string { return &s }

func TestSuccessorSharingACodeIsNotTakenForItsPredecessor(t *testing.T) {
	listed := []any{pyjson.O("session_id", int64(2), "code", "ab234", "handle", "h@m", "agent_type", "vibe")}
	service := &Service{API: rawAPI(func(string, string, any, int64) (any, error) {
		return pyjson.O("sessions", listed), nil
	})}
	if _, err := service.Sessions(FreshSessionsS); err != nil {
		t.Fatal(err)
	}
	listed = append(listed, pyjson.O("session_id", int64(3), "code", "ab234", "handle", "h@m", "agent_type", "vibe"))

	got, err := service.pick(nil, map[string]string{"ODEA_SESSION_ID": "3", "ODEA_SESSION_CODE": "ab234"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.SessionID != 3 {
		t.Fatalf("identified session %d, want the successor 3", got.SessionID)
	}
}

func TestEndedPredecessorIsNotTakenForItsSuccessor(t *testing.T) {
	listed := []any{pyjson.O("session_id", int64(3), "code", "ab234", "handle", "h@m", "agent_type", "vibe")}
	service := &Service{API: rawAPI(func(string, string, any, int64) (any, error) {
		return pyjson.O("sessions", listed), nil
	})}
	stale := map[string]string{"ODEA_SESSION_ID": "2", "ODEA_SESSION_CODE": "ab234"}

	got, err := service.pick(nil, stale, "")
	if err == nil || !strings.Contains(err.Error(), "session 2 of this shell is no longer open") {
		t.Fatalf("got %+v, %v, want a refusal naming the ended session", got, err)
	}
	var refusal *local.LocalRefusal
	if !errors.As(err, &refusal) || strings.Contains(refusal.WhatToDo, "-s <code>") {
		t.Fatalf("remedy of an ended session must not offer the shared code: %v", err)
	}
	if got, err = service.pick(nil, stale, "ab234"); err != nil || got.SessionID != 3 {
		t.Fatalf("-s by code: got %+v, %v, want session 3", got, err)
	}
}

func TestSessionsZeroFreshListAlwaysRefetches(t *testing.T) {
	calls := 0
	service := &Service{API: rawAPI(func(string, string, any, int64) (any, error) {
		calls++
		return pyjson.O("sessions", []any{}), nil
	})}
	if _, err := service.Sessions(0); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Sessions(0); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("Sessions(0) made %d API calls, want 2", calls)
	}
}
