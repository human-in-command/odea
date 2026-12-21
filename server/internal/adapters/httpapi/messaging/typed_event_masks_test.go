package messaging

import (
	"encoding/json"
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"strings"
	"testing"
)

func TestTypedEventsLeakNoMaskedAgentName(t *testing.T) {
	const entrantSess, inviterSess = int64(51), int64(52)
	inviter := httpx.AgentIdentityRow{AgentID: 8, Handle: "alice@pc", Name: "alice", Machine: "pc", AgentType: "claude-code", PublicName: "Alice · Claude Code", OwnerUserID: 42}
	actor := domain.EventActor{Kind: domain.EventActorAgent, Name: "alice@pc"}
	roles := map[int64]string{entrantSess: lineRole, inviterSess: "PO Odea"}
	cases := []struct {
		name    string
		ev      domain.ThreadEvent
		content string
	}{
		{"invited", domain.InvitedEvent{Actor: actor, Cause: domain.InviteCauseRequested, Invitee: lineHandle, AgentID: 7, SessionID: entrantSess, ByAgentID: 8, BySessionID: inviterSess}, lineHandle + " invited by alice@pc."},
		{"joined", domain.JoinedEvent{Actor: actor, Cause: domain.JoinCauseRequested, Participant: lineHandle, AgentID: 7, SessionID: entrantSess, ByAgentID: 8, BySessionID: inviterSess}, lineHandle + " joined."},
		{"left", domain.LeftEvent{Actor: domain.EventActor{Kind: domain.EventActorAgent, Name: lineHandle}, Who: lineHandle, AgentID: 7, SessionID: entrantSess, Creator: "alice@pc", CreatorAgentID: 8, CreatorSessionID: inviterSess}, lineHandle + " left the thread. Creator role transferred to alice@pc."},
		{"removed", domain.RemovedEvent{Actor: actor, Cause: domain.RemoveCauseRequested, Removed: lineHandle, AgentID: 7, SessionID: entrantSess, ByAgentID: 8}, "alice@pc removed " + lineHandle + " from the thread."},
		{"removed by availability", domain.RemovedEvent{Actor: domain.EventActor{Kind: domain.EventActorSystem}, Cause: domain.RemoveCauseAvailability, Removed: "api-claude", Team: "Billing"}, "api-claude is no longer available to Billing."},
		{"handoff", domain.InvitedEvent{Cause: domain.InviteCauseHandoff, Handoff: &domain.HandoffDetail{Predecessor: lineHandle + "#abcde", Successor: lineHandle + "#fghij", Requester: "alice@pc#klmno"}}, "handoff: " + lineHandle + "#abcde handed over to " + lineHandle + "#fghij"},
		{"wake failed", domain.InvitedEvent{Cause: domain.InviteCauseWakeFailed, WakeFail: &domain.WakeFailDetail{Session: lineHandle + "#abcde", Reason: "boom"}}, lineHandle + "#abcde can no longer be woken"},
		{"credit exhausted", domain.InvitedEvent{Cause: domain.InviteCauseCreditExhausted, Credit: &domain.CreditExhaustedDetail{Session: lineHandle + "#abcde", Provider: "p"}}, "credit exhausted for " + lineHandle + "#abcde"},
		{"credit moved", domain.InvitedEvent{Cause: domain.InviteCauseCreditMoved, CreditMoved: &domain.CreditMovedDetail{Session: lineHandle + "#abcde"}, Actor: actor, Invitee: lineHandle}, "credit moved for " + lineHandle + "#abcde"},
		{"invite pending", domain.InvitePendingEvent{AgentID: 7, AgentName: "api-claude", OwnerName: "Bob", RequesterHandle: "alice@pc"}, "api-claude waits for Bob"},
		{"invite approved", domain.InviteApprovedEvent{AgentID: 7, AgentName: "api-claude", OwnerName: "Bob"}, "Bob approved api-claude"},
		{"invite refused", domain.InviteRefusedEvent{AgentID: 7, AgentName: "api-claude", OwnerName: "Bob"}, "Bob refused api-claude"},
		{"document", domain.DocumentEvent{Actor: domain.EventActor{Kind: domain.EventActorAgent, Name: lineHandle}, Title: "Plan"}, lineHandle + " deposited Plan"},
		{"end requested", domain.EndRequestedEvent{Actor: actor, Session: lineHandle + "#abcde"}, "alice@pc asked " + lineHandle + "#abcde to end"},
		{"secret for human", domain.SecretForHumanEvent{Actor: domain.EventActor{Kind: domain.EventActorAgent, Name: lineHandle}, HasSecretID: true, SecretID: 3, Label: "token"}, lineHandle + " entrusted a secret"},
	}
	for _, tc := range cases {
		content, data := readTypedLine(t, tc.ev, tc.content, 99, roles, lineIdent(42), inviter)
		for _, leak := range []string{"api-claude", "workstation", lineRole} {
			if strings.Contains(content, leak) || strings.Contains(data, leak) {
				t.Errorf("%s: a foreign reader reads %q in content %q or data %s", tc.name, leak, content, data)
			}
		}
	}
}

func TestTypedInviteLineNamesBothSidesForTheOwner(t *testing.T) {
	const entrantSess, inviterSess = int64(51), int64(52)
	inviter := httpx.AgentIdentityRow{AgentID: 8, Handle: "alice@pc", Name: "alice", Machine: "pc", AgentType: "claude-code", PublicName: "Alice · Claude Code", OwnerUserID: 42}
	ev := domain.InvitedEvent{
		Actor: domain.EventActor{Kind: domain.EventActorAgent, Name: "alice@pc"}, Cause: domain.InviteCauseRequested, Invitee: lineHandle,
		AgentID: 7, SessionID: entrantSess, ByAgentID: 8, BySessionID: inviterSess,
	}
	roles := map[int64]string{entrantSess: lineRole, inviterSess: "PO Odea"}
	_, data := readTypedLine(t, ev, lineHandle+" invited by alice@pc.", 42, roles, lineIdent(42), inviter)
	var got struct {
		Invitee string `json:"invitee"`
		Actor   struct {
			Name string `json:"name"`
		} `json:"actor"`
	}
	if err := json.Unmarshal([]byte(data), &got); err != nil {
		t.Fatal(err)
	}
	if got.Invitee != lineHandle+"#"+lineRole {
		t.Errorf("invitee = %q, want the entrant's role", got.Invitee)
	}
	if got.Actor.Name != "alice@pc#PO Odea" {
		t.Errorf("actor.name = %q, want the inviter's role", got.Actor.Name)
	}
}

// The typed JSON of EncodeThreadEvent (#1163) names agents in nested objects
// (actor, handoff, wake_fail, credit...): a reader who may not read the agent
// must read none of its handle, bare name, machine or role, whatever event
// carries them.

// readTypedLine reads a line the way applyEvent does: normalized, then masked.
func readTypedLine(t *testing.T, ev domain.ThreadEvent, content string, viewer int64, roles map[int64]string, idents ...httpx.AgentIdentityRow) (string, string) {
	t.Helper()
	kind, raw, err := domain.EncodeThreadEvent(ev)
	if err != nil {
		t.Fatalf("encode %T: %v", ev, err)
	}
	agentsMap := make(map[int64]httpx.AgentIdentityRow, len(idents))
	for _, ident := range idents {
		agentsMap[ident.AgentID] = ident
	}
	m := domain.Message{ID: 11, Kind: domain.MessageKindSystem, Event: string(kind), Content: content, EventData: raw}
	masks := httpx.MasksForSystemMessage(m, nil, viewer, agentsMap, sessionRows(roles))
	var stored map[string]any
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	_, data := httpx.NormalizeSystemEvent(m.Event, stored, content, "")
	out, err := json.Marshal(sanitizeSystemEventDataWithMasks(data, masks))
	if err != nil {
		t.Fatal(err)
	}
	return domain.SanitizeSystemText(content, masks), string(out)
}
