package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// The readers of stored event data understand both shapes: the legacy flat keys of
// rows written before #1163 and the typed JSON of EncodeThreadEvent.

func encodedMap(t *testing.T, ev ThreadEvent) map[string]any {
	t.Helper()
	_, raw, err := EncodeThreadEvent(ev)
	if err != nil {
		t.Fatalf("encode %T: %v", ev, err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestIsSilentSystemEventReadsBothShapes(t *testing.T) {
	handoff := &HandoffDetail{Predecessor: "a@m#abcde", Successor: "b@m#fghij"}
	cases := []struct {
		name  string
		event string
		data  []byte
		want  bool
	}{
		{"legacy handoff", "invited", []byte(`{"by":"handoff","predecessor":"x"}`), true},
		{"typed handoff", "invited", mustEncode(t, InvitedEvent{Cause: InviteCauseHandoff, Handoff: handoff}), true},
		{"legacy credit", "invited", []byte(`{"by":"credit_exhausted"}`), true},
		{"typed credit", "invited", mustEncode(t, InvitedEvent{Cause: InviteCauseCreditExhausted, Credit: &CreditExhaustedDetail{Session: "s", Provider: "p"}}), true},
		{"typed invitation", "invited", mustEncode(t, InvitedEvent{Cause: InviteCauseRequested, Actor: EventActor{Name: "a@m"}, Invitee: "b@m"}), false},
		{"typed zdr notice", "invited", mustEncode(t, InvitedEvent{Cause: InviteCauseZDR, ZDR: &ZDRDetail{Label: "x"}}), false},
		{"legacy archive", "document", []byte(`{"archive_doc":"archived"}`), true},
		{"typed archive", "document", mustEncode(t, DocumentEvent{Actor: EventActor{Name: "a"}, Title: "t", ArchiveAction: DocumentArchiveAction("archived")}), true},
		{"typed pin", "document", mustEncode(t, DocumentEvent{Actor: EventActor{Name: "a"}, Title: "t", PinAction: DocumentPinAction("pinned")}), true},
		{"typed ready without files", "document", mustEncode(t, DocumentEvent{Actor: EventActor{Name: "a"}, Title: "t", Action: DocumentActionReady}), true},
		{"typed ready with files", "document", mustEncode(t, DocumentEvent{Actor: EventActor{Name: "a"}, Title: "t", Action: DocumentActionReady, Files: 2}), true},
		{"typed attach without files", "document", mustEncode(t, DocumentEvent{Actor: EventActor{Name: "a"}, Title: "t", Action: DocumentActionAttach}), false},
	}
	for _, tc := range cases {
		if got := IsSilentSystemEvent(tc.event, tc.data); got != tc.want {
			t.Errorf("%s: IsSilentSystemEvent = %v, want %v (%s)", tc.name, got, tc.want, tc.data)
		}
	}
}

func mustEncode(t *testing.T, ev ThreadEvent) []byte {
	t.Helper()
	_, raw, err := EncodeThreadEvent(ev)
	if err != nil {
		t.Fatalf("encode %T: %v", ev, err)
	}
	return raw
}

func TestIsQuietSystemEventReadsBothShapes(t *testing.T) {
	typed := mustEncode(t, InvitedEvent{Cause: InviteCauseZDR, ZDR: &ZDRDetail{Label: "x", Subscription: "s"}})
	for name, data := range map[string][]byte{"legacy": []byte(`{"by":"zdr"}`), "typed": typed} {
		if !IsQuietSystemEvent("invited", data) {
			t.Errorf("%s ZDR notice is not quiet", name)
		}
	}
	if IsQuietSystemEvent("invited", mustEncode(t, InvitedEvent{Cause: InviteCauseRequested, Actor: EventActor{Name: "a"}, Invitee: "b"})) {
		t.Error("an invitation is quiet")
	}
}

func TestParticipantIdentityFieldsRoundTrip(t *testing.T) {
	inv := InvitedEvent{
		Actor: EventActor{Kind: EventActorAgent, Name: "a@m"}, Cause: InviteCauseRequested, Invitee: "b@m",
		AgentID: 2, SessionID: 22, ByAgentID: 1, BySessionID: 11,
	}
	rem := RemovedEvent{
		Actor: EventActor{Kind: EventActorAgent, Name: "a@m"}, Cause: RemoveCauseRequested, Removed: "b@m",
		AgentID: 2, SessionID: 22, ByAgentID: 1, BySessionID: 11, Creator: "c@m", CreatorAgentID: 3, CreatorSessionID: 33,
	}
	left := LeftEvent{Actor: EventActor{Kind: EventActorAgent, Name: "b@m"}, Who: "b@m", AgentID: 2, SessionID: 22, Creator: "c@m", CreatorAgentID: 3, CreatorSessionID: 33}
	joined := JoinedEvent{Actor: EventActor{Kind: EventActorAgent, Name: "a@m"}, Cause: JoinCauseRequested, Participant: "b@m", AgentID: 2, SessionID: 22, ByAgentID: 1, BySessionID: 11}
	for _, ev := range []ThreadEvent{inv, rem, left, joined} {
		kind, raw, err := EncodeThreadEvent(ev)
		if err != nil {
			t.Fatalf("encode %T: %v", ev, err)
		}
		got, err := DecodeThreadEvent(string(kind), raw, "", "")
		if err != nil {
			t.Fatalf("decode %T: %v", ev, err)
		}
		if !reflect.DeepEqual(got, ev) {
			t.Errorf("%T round trip:\n got %+v\nwant %+v", ev, got, ev)
		}
	}
}

func TestEntryLineSpeakersReadsTypedFields(t *testing.T) {
	data := mustEncode(t, InvitedEvent{
		Actor: EventActor{Kind: EventActorAgent, Name: "a@m"}, Cause: InviteCauseRequested, Invitee: "b@m",
		AgentID: 2, SessionID: 22, ByAgentID: 1, BySessionID: 11,
	})
	got := EntryLineSpeakers(data)
	want := map[string]EntryLineSpeaker{
		"invitee":    {Field: "invitee", AgentID: 2, SessionID: 22},
		"actor.name": {Field: "actor.name", AgentID: 1, SessionID: 11},
	}
	if len(got) != len(want) {
		t.Fatalf("speakers = %+v, want %+v", got, want)
	}
	for _, s := range got {
		if want[s.Field] != s {
			t.Errorf("speaker %+v, want %+v", s, want[s.Field])
		}
	}
}

func TestSessionNamesReadNestedTypedFields(t *testing.T) {
	data := map[string]any{
		"cause":   "handoff",
		"actor":   map[string]any{"kind": "agent", "name": "a@m#abcde"},
		"handoff": map[string]any{"predecessor": "a@m#abcde", "successor": "b@m#fghij", "reason": "a@m#abcde stays text"},
		"invitee": "b@m#fghij",
	}
	refs := map[string]string{}
	AddSessionRefs(refs, data)
	if refs["a@m#abcde"] != "abcde" || refs["b@m#fghij"] != "fghij" {
		t.Fatalf("refs = %v", refs)
	}
	named := NameSessions(data, map[string]string{"a@m#abcde": "lead", "b@m#fghij": "dev"})
	if named["invitee"] != "b@m#dev" {
		t.Errorf("invitee = %v", named["invitee"])
	}
	if got := named["actor"].(map[string]any)["name"]; got != "a@m#lead" {
		t.Errorf("actor.name = %v", got)
	}
	h := named["handoff"].(map[string]any)
	if h["predecessor"] != "a@m#lead" || h["successor"] != "b@m#dev" || h["reason"] != "a@m#abcde stays text" {
		t.Errorf("handoff = %v", h)
	}
}

func TestGuestThreadLineReadsTypedEvents(t *testing.T) {
	gw := GatewayRecord{ID: 7, Name: "Guest"}
	const secret = "dev@workstation#abcde: internal reason"
	for _, tc := range []struct {
		name  string
		event string
		ev    ThreadEvent
		want  string
		shown bool
	}{
		{"own gateway entry", "joined", JoinedEvent{Actor: EventActor{Kind: EventActorGateway}, Cause: JoinCauseGateway, Participant: "Guest", Gateway: &GatewayEventDetail{Step: GatewayStepEntry, GatewayID: 7}}, secret, true},
		{"other gateway entry", "joined", JoinedEvent{Actor: EventActor{Kind: EventActorGateway}, Cause: JoinCauseGateway, Participant: "Other", Gateway: &GatewayEventDetail{Step: GatewayStepEntry, GatewayID: 8}}, "", false},
		{"gateway entry by name", "joined", JoinedEvent{Actor: EventActor{Kind: EventActorGateway}, Cause: JoinCauseGateway, Participant: "Guest", Gateway: &GatewayEventDetail{Step: GatewayStepEntry}}, secret, true},
		{"gateway expiry of another name", "removed", RemovedEvent{Actor: EventActor{Kind: EventActorGateway}, Cause: RemoveCauseGateway, Removed: "Other", Gateway: &GatewayEventDetail{Step: GatewayStepExpired}}, "", false},
		{"participant joined", "joined", JoinedEvent{Actor: EventActor{Kind: EventActorAgent, Name: "a"}, Cause: JoinCauseRequested, Participant: "b@m"}, GuestLineJoined, true},
		{"invitation", "invited", InvitedEvent{Actor: EventActor{Name: "a"}, Cause: InviteCauseRequested, Invitee: "b@m"}, GuestLineJoined, true},
		{"accepted invitation", "invited", InvitedEvent{Actor: EventActor{Name: "a"}, Cause: InviteCauseRequested, Invitee: "b@m", Pending: InvitePendingStateAccepted}, GuestLineJoined, true},
		{"pending invitation", "invited", InvitedEvent{Actor: EventActor{Name: "a"}, Cause: InviteCauseRequested, Invitee: "b@m", Pending: InvitePendingStatePending}, "", false},
		{"expired invitation", "invited", InvitedEvent{Actor: EventActor{Name: "a"}, Cause: InviteCauseRequested, Invitee: "b@m", Pending: InvitePendingStateExpired}, "", false},
		{"handoff", "invited", InvitedEvent{Cause: InviteCauseHandoff, Handoff: &HandoffDetail{Predecessor: "a", Successor: "b"}}, "", false},
		{"credit alert", "invited", InvitedEvent{Cause: InviteCauseCreditExhausted, Credit: &CreditExhaustedDetail{Session: "s", Provider: "p"}}, "", false},
		{"left", "left", LeftEvent{Actor: EventActor{Kind: EventActorAgent}, Who: "b@m"}, GuestLineLeft, true},
	} {
		line, ok := GuestThreadLine(MessageKindSystem, tc.event, secret, encodedLine(t, tc.ev), gw, nil)
		if ok != tc.shown || (ok && line.Content != tc.want) {
			t.Errorf("%s = (%q, %v), want (%q, %v)", tc.name, line.Content, ok, tc.want, tc.shown)
		}
	}
}

func TestHandoffLineReadsTypedEvents(t *testing.T) {
	ev := InvitedEvent{Cause: InviteCauseHandoff, Handoff: &HandoffDetail{
		HandoffID: 9, Predecessor: "a@m#abcde", PredecessorSessionID: 1, Successor: "b@m#fghij", SuccessorSessionID: 2,
		Reason: "private reason", Requester: "boss@m", Trigger: "manual",
	}}
	data := encodedLine(t, ev)
	if !IsHandoffLine(data) || HandoffLineID(data) != 9 {
		t.Fatalf("IsHandoffLine = %v, id = %d", IsHandoffLine(data), HandoffLineID(data))
	}
	content, shared := SharedHandoffLine(data)
	if content != HandoffLineContent("a@m#abcde", "b@m#fghij") {
		t.Errorf("content = %q", content)
	}
	detail := encodedMap(t, shared)["handoff"].(map[string]any)
	for _, private := range []string{"reason", "requester", "trigger", "handoff_id"} {
		if _, leaked := detail[private]; leaked {
			t.Errorf("shared line keeps %q", private)
		}
	}
	raw, _ := json.Marshal(shared)
	if _, err := DecodeThreadEvent("invited", raw, "", ""); err != nil {
		t.Errorf("the shared line no longer decodes: %v", err)
	}
	note := encodedLine(t, InvitedEvent{Cause: InviteCauseHandoff, Handoff: &HandoffDetail{Predecessor: "a@m#abcde", Stage: HandoffLineStageNoteDeposited, Hibernated: true}})
	if c, _ := SharedHandoffLine(note); c != HandoffNoteDepositedContent("a@m#abcde", true) {
		t.Errorf("note content = %q", c)
	}
}

func TestTeamThreadSystemLineReadsBothShapes(t *testing.T) {
	legacy := []byte(`{"by":"wake_failed","session":"dev@m#abcde","session_id":4,"tool":"secret-tool","machine":"secret-machine"}`)
	typed := mustEncode(t, InvitedEvent{Cause: InviteCauseWakeFailed, WakeFail: &WakeFailDetail{Session: "dev@m#abcde", SessionID: 4, Reason: "boom", Tool: "secret-tool", Machine: "secret-machine"}})
	for name, data := range map[string][]byte{"legacy": legacy, "typed": typed} {
		line, out, show := TeamThreadSystemLine("invited", "raw content", data)
		if !show || line != "dev@m#abcde can no longer be woken, its messages wait: its tool does not answer" {
			t.Fatalf("%s: line = %q, show = %v", name, line, show)
		}
		for _, secret := range []string{"secret-tool", "secret-machine", "boom"} {
			if containsBytes(out, secret) {
				t.Errorf("%s: scrubbed data keeps %q: %s", name, secret, out)
			}
		}
		ev, err := DecodeThreadEvent("invited", out, "", "")
		if err != nil || ev.(InvitedEvent).WakeFail.SessionID != 4 {
			t.Errorf("%s: scrubbed data decodes to %v, %v", name, ev, err)
		}
	}
	failed := mustEncode(t, LaunchFailedEvent{Action: 5, Reason: "no machine", Machine: "secret-machine"})
	for name, data := range map[string][]byte{"legacy": []byte(`{"action":5,"reason":"no machine","machine":"secret-machine"}`), "typed": failed} {
		_, out, show := TeamThreadSystemLine("launch_failed", "", data)
		if !show || containsBytes(out, "secret-machine") || containsBytes(out, "no machine") {
			t.Errorf("%s: launch_failed shown = %v, data = %s", name, show, out)
		}
	}
	if _, _, show := TeamThreadSystemLine("launch_failed", "", []byte(`{"reason":"x"}`)); show {
		t.Error("a launch refused at once is shown to the team")
	}
}

func containsBytes(b []byte, s string) bool { return strings.Contains(string(b), s) }

func TestSilentLinesOfTheTypedShape(t *testing.T) {
	for name, ev := range map[string]ThreadEvent{
		"credit moved":  CreditMovedLineEvent("a@m#x", "anthropic", "codex", "m", "turn_cut"),
		"turn cut wait": TurnCutWaitEvent("anthropic", "a@m#x"),
	} {
		kind, raw, err := EncodeThreadEvent(ev)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !IsSilentSystemEvent(string(kind), raw) {
			t.Errorf("%s: not silent: %s", name, raw)
		}
	}
}

// A team thread learns of a credit line only that the session waits or changed: no
// subscription, tool, model, window nor time.
func TestTeamThreadSystemLineHidesTheSubscription(t *testing.T) {
	secrets := []string{"secret-provider", "secret-tool", "secret-model", "secret-window", "secret@machine"}
	cases := map[string]struct {
		event, want string
		data        []byte
	}{
		"wait": {"invited", "A session is waiting: its usage limit is reached.",
			mustEncode(t, TurnCutWaitEvent("secret-provider", "secret@machine#abcde"))},
		"exhausted": {"invited", "A session is waiting: its usage limit is reached.",
			mustEncode(t, InvitedEvent{Cause: InviteCauseCreditExhausted, Credit: &CreditExhaustedDetail{Provider: "secret-provider", Session: "secret@machine#abcde", Window: "secret-window", ResetsAt: "2026-12-20T15:00:00Z", Suspended: true}})},
		"legacy exhausted": {"invited", "A session is waiting: its usage limit is reached.",
			[]byte(`{"by":"credit_exhausted","provider":"secret-provider","session":"secret@machine#abcde"}`)},
		"moved": {"invited", "A session changed.",
			mustEncode(t, CreditMovedLineEvent("secret@machine#abcde", "secret-provider", "secret-tool", "secret-model", "turn_cut"))},
		"legacy moved": {"invited", "A session changed.",
			[]byte(`{"by":"credit_moved","session":"secret@machine#abcde","tool":"secret-tool","model":"secret-model","provider":"secret-provider"}`)},
		"resume": {"wake", "A usage limit is lifted: if it cut your last turn, resume the work left unfinished.",
			mustEncode(t, TurnCutResumeEvent("The usage limit of secret@machine#abcde (secret-provider) is lifted: resume"))},
	}
	for name, c := range cases {
		line, out, show := TeamThreadSystemLine(c.event, "raw secret-provider secret-tool content", c.data)
		if !show || line != c.want {
			t.Fatalf("%s: line = %q, show = %v", name, line, show)
		}
		for _, secret := range secrets {
			if containsBytes(out, secret) || strings.Contains(line, secret) {
				t.Errorf("%s: keeps %q: %s", name, secret, out)
			}
		}
		if _, err := DecodeThreadEvent(c.event, out, line, ""); err != nil {
			t.Errorf("%s: scrubbed data does not decode: %v", name, err)
		}
		if c.event == "invited" && !IsSilentSystemEvent(c.event, out) {
			t.Errorf("%s: a credit line stays silent (never delivered to the sessions): %s", name, out)
		}
	}
}

func encodedLine(t *testing.T, ev ThreadEvent) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(encodedMap(t, ev))
	if err != nil {
		t.Fatal(err)
	}
	return b
}
