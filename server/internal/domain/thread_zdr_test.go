package domain

import (
	"strings"
	"testing"
)

func TestThreadZDRNotices(t *testing.T) {
	z := ThreadZDR{
		Accounts: []ToolAccount{
			{ID: 1, Provider: "anthropic"},
			{ID: 2, Provider: "cursor", ZDR: ZDRMarkYes},
		},
		Installations: []Installation{
			{MachineID: 10, Tool: "claude-code"},
			{MachineID: 10, Tool: "cursor-agent", Capabilities: []byte(`{"models":[
				{"id":"safe-one","label":"Safe"},{"id":"leaky-one","label":"Leaky (NO ZDR)"}]}`)},
		},
	}
	session := func(thread, id int64, tool, model string, client bool) ThreadSession {
		return ThreadSession{ThreadID: thread, SessionID: id, AgentID: id, MachineID: 10, Name: "session " + model, Tool: tool, Model: model, ClientZDR: client}
	}
	z.Sessions = []ThreadSession{
		session(1, 1, "claude-code", "", false),
		session(2, 2, "cursor-agent", "safe-one", true),
		session(3, 3, "cursor-agent", "safe-one", true),
		session(3, 4, "cursor-agent", "safe-one", false),
		session(3, 5, "", "", false),
		session(4, 6, "cursor-agent", "safe-one", true),
		session(4, 7, "claude-code", "", false),
		session(4, 8, "claude-code", "", false),
		session(4, 9, "cursor-agent", "leaky-one", false),
		session(5, 10, "claude-code", "x", true),
		session(5, 11, "claude-code", "", false),
	}
	got := z.Notices()
	if len(got) != 3 {
		t.Fatalf("notices = %+v, want 3", got)
	}
	for i, want := range []ThreadZDRNotice{
		{ThreadID: 4, Subscription: "anthropic", Label: "Claude Code"},
		{ThreadID: 4, Subscription: "cursor:leaky-one", Label: "Cursor (leaky-one)"},
		{ThreadID: 5, Subscription: "anthropic", Label: "Claude Code", Client: true},
	} {
		n := got[i]
		if n.ThreadID != want.ThreadID || n.Subscription != want.Subscription || n.Label != want.Label || n.Client != want.Client {
			t.Errorf("notice %d = %+v, want %+v", i, n, want)
		}
		if !IsQuietSystemEvent("invited", mustEncode(t, n.Event())) {
			t.Errorf("notice %d would wake agents", i)
		}
	}
	if line := got[0].Line(); line != "Claude Code is not ZDR: talk freely, without the client's confidential data." {
		t.Errorf("line = %q", line)
	}
	if line := got[2].Line(); !strings.Contains(line, "session x") || !strings.Contains(line, "The owner decides.") {
		t.Errorf("client line = %q", line)
	}

	plain, client := got[0], got[0]
	client.Client = true
	if !plain.Said([]ThreadZDRNotice{plain}) || !plain.Said([]ThreadZDRNotice{client}) || !client.Said([]ThreadZDRNotice{client}) {
		t.Error("a line already written is written again")
	}
	if client.Said([]ThreadZDRNotice{plain}) || plain.Said([]ThreadZDRNotice{got[1], got[2]}) || plain.Said(nil) {
		t.Error("a line still due is skipped")
	}
}

func TestThreadZDRArrivalWarning(t *testing.T) {
	z := ThreadZDR{
		Accounts: []ToolAccount{{ID: 1, Provider: "anthropic"}, {ID: 2, Provider: "cursor", ZDR: ZDRMarkYes}},
		Sessions: []ThreadSession{
			{ThreadID: 1, SessionID: 1, Tool: "cursor-agent", ClientZDR: true},
			{ThreadID: 1, SessionID: 2, Tool: "claude-code"},
			{ThreadID: 1, SessionID: 3, Tool: "cursor-agent"},
			{ThreadID: 2, SessionID: 4, Tool: "claude-code"},
		},
	}
	only := func(id int64) func(ThreadSession) bool {
		return func(s ThreadSession) bool { return s.SessionID == id }
	}
	if code, warning := z.ArrivalNotice(1, true, only(2)); code != InviteWarningNonZDRInClientZDRThreadWithHistory || !strings.Contains(warning, "Claude Code is not ZDR") || !strings.Contains(warning, "already written") {
		t.Errorf("notice with history = (%q, %q)", code, warning)
	}
	if code, warning := z.ArrivalNotice(1, false, only(2)); code != InviteWarningNonZDRInClientZDRThread || warning == "" || strings.Contains(warning, "already written") {
		t.Errorf("notice without history = (%q, %q)", code, warning)
	}
	if code, warning := z.ArrivalNotice(1, true, only(1)); code != InviteWarningClientZDRInNonZDRThread || !strings.Contains(warning, "works for a client") {
		t.Errorf("notice for the client's session = (%q, %q)", code, warning)
	}
	if warning := z.ArrivalWarning(1, true, only(2)); !strings.Contains(warning, "Claude Code is not ZDR") || !strings.Contains(warning, "already written") {
		t.Errorf("warning = %q", warning)
	}
	for _, id := range []int64{3, 4} {
		for _, thread := range []int64{1, 2} {
			if code, warning := z.ArrivalNotice(thread, true, only(id)); code != "" || warning != "" {
				t.Errorf("session %d in thread %d: (%q, %q), want none", id, thread, code, warning)
			}
		}
	}
}

func TestQuietItemsWaitForAnother(t *testing.T) {
	quiet, message := DeliveryItem{MessageID: 1, Quiet: true}, DeliveryItem{MessageID: 2}
	if got := WithoutLoneQuietItems([]DeliveryItem{quiet, quiet}); len(got) != 0 {
		t.Errorf("quiet items alone: %+v", got)
	}
	if got := WithoutLoneQuietItems([]DeliveryItem{quiet, message}); len(got) != 2 {
		t.Errorf("with a message: %+v", got)
	}
	for _, raw := range []string{``, `{}`, `{"by":"handoff"}`, `{"by":3}`, `not json`} {
		if IsQuietSystemEvent("invited", []byte(raw)) {
			t.Errorf("%q is quiet", raw)
		}
	}
	if IsQuietSystemEvent("joined", []byte(`{"by":"zdr"}`)) {
		t.Error("another event is quiet")
	}
}
