package messaging

import (
	"encoding/json"
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"reflect"
	"strings"
	"testing"
)

// The contract of event_data (#1163): the table of shapes by event name lists
// every event the domain knows, under the name the response carries; and what the
// server serves after the masks of the names still reads back into the structure
// of its event, so the type of the response does not lie.

func TestEventDataByNameListsEveryEventUnderItsName(t *testing.T) {
	t.Parallel()
	typ := reflect.TypeOf(httpx.EventDataByName{})
	byName := map[string]reflect.Type{}
	for i := 0; i < typ.NumField(); i++ {
		name := strings.Split(typ.Field(i).Tag.Get("json"), ",")[0]
		byName[name] = typ.Field(i).Type
	}
	for _, kind := range domain.AllEventKinds() {
		field, ok := byName[string(kind)]
		if !ok {
			t.Errorf("event %q has no entry in eventDataByName", kind)
			continue
		}
		ev, isEvent := reflect.New(field).Elem().Interface().(domain.ThreadEvent)
		if !isEvent || ev.Kind() != kind {
			t.Errorf("entry %q holds %s, whose kind is not %q", kind, field, kind)
		}
		delete(byName, string(kind))
	}
	for name := range byName {
		t.Errorf("eventDataByName entry %q is no event of the domain", name)
	}
}

// requireServedKeys fails when the served object lacks a key its event declares
// required: the keys without omitempty.
func requireServedKeys(t *testing.T, ev domain.ThreadEvent, served []byte) {
	t.Helper()
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(served, &keys); err != nil {
		t.Fatal(err)
	}
	typ := reflect.TypeOf(ev)
	for i := 0; i < typ.NumField(); i++ {
		parts := strings.Split(typ.Field(i).Tag.Get("json"), ",")
		if parts[0] == "" || parts[0] == "-" || (len(parts) > 1 && parts[1] == "omitempty") {
			continue
		}
		if _, ok := keys[parts[0]]; !ok {
			t.Errorf("%T: the served object lacks the required key %q: %s", ev, parts[0], served)
		}
	}
}

// TestSharedHandoffLineReadsBackIntoItsEvent serves a handoff line to a reader who
// does not own the handoff, then names its sessions: the line is still an invited
// event with its required keys, and nothing of its actor leaves.
func TestSharedHandoffLineReadsBackIntoItsEvent(t *testing.T) {
	ev := domain.InvitedEvent{Actor: domain.EventActor{Kind: domain.EventActorAgent, Name: "alice@pc"}, Cause: domain.InviteCauseHandoff,
		Handoff: &domain.HandoffDetail{HandoffID: 3, Predecessor: "a@m#abcde", Successor: "a@m#fghij", PredecessorSessionID: 7, SuccessorSessionID: 8, Reason: "private", Requester: "boss@m"}}
	_, raw, err := domain.EncodeThreadEvent(ev)
	if err != nil {
		t.Fatal(err)
	}
	_, shared := domain.SharedHandoffLine(raw)
	b, err := json.Marshal(shared)
	if err != nil {
		t.Fatal(err)
	}
	named, err := json.Marshal(domain.NameSessions(mustMap(t, b), map[string]string{"a@m#abcde": "Dev"}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(named), "alice") || strings.Contains(string(named), "private") {
		t.Errorf("the shared line leaks: %s", named)
	}
	if _, err := domain.DecodeThreadEvent("invited", named, "", ""); err != nil {
		t.Errorf("the shared line does not decode again: %v (%s)", err, named)
	}
	strict := json.NewDecoder(strings.NewReader(string(named)))
	strict.DisallowUnknownFields()
	var back domain.InvitedEvent
	if err := strict.Decode(&back); err != nil {
		t.Errorf("the shared keys are not those of InvitedEvent: %v", err)
	}
	requireServedKeys(t, ev, named)
}

// TestMaskedEventDataReadsBackIntoItsEvent serves every typed event to a reader who
// may not read the agents, then decodes the served object again: the names the mask
// replaced do not break the structure of the event.
func TestMaskedEventDataReadsBackIntoItsEvent(t *testing.T) {
	const entrantSess, inviterSess = int64(51), int64(52)
	inviter := httpx.AgentIdentityRow{AgentID: 8, Handle: "alice@pc", Name: "alice", Machine: "pc", AgentType: "claude-code", PublicName: "Alice · Claude Code", OwnerUserID: 42}
	actor := domain.EventActor{Kind: domain.EventActorAgent, Name: "alice@pc"}
	roles := map[int64]string{entrantSess: lineRole, inviterSess: "PO Odea"}
	events := []domain.ThreadEvent{
		domain.InvitedEvent{Actor: actor, Cause: domain.InviteCauseRequested, Invitee: lineHandle, AgentID: 7, SessionID: entrantSess, ByAgentID: 8, BySessionID: inviterSess},
		domain.JoinedEvent{Actor: actor, Cause: domain.JoinCauseRequested, Participant: lineHandle, AgentID: 7, SessionID: entrantSess, ByAgentID: 8, BySessionID: inviterSess},
		domain.LeftEvent{Actor: domain.EventActor{Kind: domain.EventActorAgent, Name: lineHandle}, Who: lineHandle, AgentID: 7, SessionID: entrantSess},
		domain.RemovedEvent{Actor: actor, Cause: domain.RemoveCauseRequested, Removed: lineHandle, AgentID: 7, SessionID: entrantSess, ByAgentID: 8},
		domain.DocumentEvent{Actor: domain.EventActor{Kind: domain.EventActorAgent, Name: lineHandle}, Title: "Plan"},
		domain.EndRequestedEvent{Actor: actor, Session: lineHandle + "#abcde"},
		domain.StepAddedEvent{Actor: actor, Body: "Check " + lineHandle, Status: domain.ThreadStepStatusInProgress, StepID: 1},
		domain.StepStatusEvent{Actor: actor, Body: "Check " + lineHandle, From: domain.ThreadStepStatusInProgress, To: domain.ThreadStepStatusDone, StepID: 1},
		domain.StepRemovedEvent{Actor: actor, Body: "Drop " + lineHandle, Status: domain.ThreadStepStatusToDiscuss, StepID: 2},
	}
	for _, viewer := range []int64{42, 99} {
		for _, ev := range events {
			kind, raw, err := domain.EncodeThreadEvent(ev)
			if err != nil {
				t.Fatalf("encode %T: %v", ev, err)
			}
			agentsMap := map[int64]httpx.AgentIdentityRow{7: lineIdent(42), 8: inviter}
			m := domain.Message{ID: 11, Kind: domain.MessageKindSystem, Event: string(kind), Content: "x", EventData: raw}
			masks := httpx.MasksForSystemMessage(m, nil, viewer, agentsMap, sessionRows(roles))
			var stored map[string]any
			if err := json.Unmarshal(raw, &stored); err != nil {
				t.Fatal(err)
			}
			served, data := httpx.NormalizeSystemEvent(m.Event, stored, m.Content, "")
			masked, err := json.Marshal(sanitizeSystemEventDataWithMasks(data, masks))
			if err != nil {
				t.Fatal(err)
			}
			again, err := domain.DecodeThreadEvent(served, masked, "", "")
			if err != nil {
				t.Errorf("viewer %d, %s: the served data does not decode again: %v (%s)", viewer, kind, err, masked)
				continue
			}
			if reflect.TypeOf(again) != reflect.TypeOf(ev) {
				t.Errorf("viewer %d, %s: decodes as %T, want %T", viewer, kind, again, ev)
			}
			strict := json.NewDecoder(strings.NewReader(string(masked)))
			strict.DisallowUnknownFields()
			target := reflect.New(reflect.TypeOf(ev))
			if err := strict.Decode(target.Interface()); err != nil {
				t.Errorf("viewer %d, %s: the served keys are not those of %T: %v", viewer, kind, ev, err)
			}
			requireServedKeys(t, ev, masked)
		}
	}
}
