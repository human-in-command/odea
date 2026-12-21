package messaging

import (
	"encoding/json"
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"testing"
)

func servedField(data map[string]any, path ...string) any {
	var cur any = data
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[p]
	}
	return cur
}

func TestServedLinesKeepTheRoleOfEachSession(t *testing.T) {
	const entrantSess, inviterSess = int64(61), int64(62)
	roles := map[int64]string{entrantSess: "Entrant", inviterSess: "Inviter"}
	oldInvited := map[string]any{"invite": lineHandle, "agent_id": 7, "session_id": entrantSess, "qui": lineHandle, "by_agent_id": 7, "by_session_id": inviterSess}
	typedInvited := map[string]any{"cause": "requested", "invitee": lineHandle, "actor": map[string]any{"name": lineHandle}, "agent_id": 7, "session_id": entrantSess, "by_agent_id": 7, "by_session_id": inviterSess}
	oldJoined := map[string]any{"who": lineHandle, "agent_id": 7, "session_id": entrantSess, "by": lineHandle, "by_agent_id": 7, "by_session_id": inviterSess}
	for _, tc := range []struct {
		name, event string
		stored      map[string]any
		guest       []string
	}{
		{"old invited", "invited", oldInvited, []string{"invitee"}},
		{"typed invited", "invited", typedInvited, []string{"invitee"}},
		{"old joined", "joined", oldJoined, []string{"participant"}},
	} {
		data := serveLine(t, tc.event, tc.stored, 42, roles)
		if got := servedField(data, tc.guest[0]); got != lineHandle+"#Entrant" {
			t.Errorf("%s: %s = %v, want the entrant's role", tc.name, tc.guest[0], got)
		}
		if got := servedField(data, "actor", "name"); got != lineHandle+"#Inviter" {
			t.Errorf("%s: actor.name = %v, want the inviter's role", tc.name, got)
		}
		foreign := serveLine(t, tc.event, tc.stored, 99, roles)
		if got := servedField(foreign, tc.guest[0]); got != linePublic {
			t.Errorf("%s: a foreign reader reads %v, want the public name", tc.name, got)
		}
		if got := servedField(foreign, "actor", "name"); got != linePublic {
			t.Errorf("%s: a foreign reader reads actor.name %v, want the public name", tc.name, got)
		}
	}
}

// The served event reads the role of each session under the field names of the
// typed shape, whatever field names the stored row used (#1163): one agent, two
// sessions, each side keeps its own role.

// serveLine reads a stored row the way applyEvent does and returns the served data.
func serveLine(t *testing.T, event string, stored map[string]any, viewer int64, roles map[int64]string) map[string]any {
	t.Helper()
	raw, err := json.Marshal(stored)
	if err != nil {
		t.Fatal(err)
	}
	m := domain.Message{ID: 11, Kind: domain.MessageKindSystem, Event: event, Content: lineHandle + " line", EventData: raw}
	agentsMap := map[int64]httpx.AgentIdentityRow{7: lineIdent(42)}
	masks := httpx.MasksForSystemMessage(m, nil, viewer, agentsMap, sessionRows(roles))
	var rawMap any
	_ = json.Unmarshal(raw, &rawMap)
	_, data := httpx.NormalizeSystemEvent(event, rawMap, m.Content, "")
	return sanitizeSystemEventDataWithMasks(data, masks)
}
