package messaging

import (
	"encoding/json"
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"testing"
)

func TestSrvAnyLotH1WireParity(t *testing.T) {
	t.Parallel()

	assertFrozenWire := func(t *testing.T, name string, dto any, wantJSON string) {
		t.Helper()
		got, err := json.Marshal(dto)
		if err != nil {
			t.Fatalf("%s: marshal dto: %v", name, err)
		}
		if string(got) != wantJSON {
			t.Fatalf("%s raw bytes mismatch:\n got: %s\nwant: %s", name, got, wantJSON)
		}
	}

	t.Run("threadDetailParticipantResponse preserves state including nil, empty, and unknown", func(t *testing.T) {
		assertFrozenWire(t, "will_not_answer", threadDetailParticipantResponse{
			Role:  domain.ParticipantRoleMember,
			State: httpx.PtrOf(domain.SessionState(domain.SessionStateWillNotAnswer)),
		}, `{"activity":null,"added_by":null,"agent_type":"","answer":null,"capabilities":null,"effort":null,"handle":null,"handoff":null,"hibernated":false,"in_turn":null,"is_mine":false,"joined_at":"","launch":null,"level":null,"machine":null,"metrics":null,"model":null,"name":"","presence":null,"presence_at":null,"presence_note":null,"reads_from":0,"repo":null,"requested_level":null,"role":"member","session_code":null,"session_ended_at":null,"session_id":null,"session_role":null,"state":"will_not_answer","takeover_of":null,"warning_code":null}`)

		assertFrozenWire(t, "nil", threadDetailParticipantResponse{
			Role: domain.ParticipantRoleMember,
		}, `{"activity":null,"added_by":null,"agent_type":"","answer":null,"capabilities":null,"effort":null,"handle":null,"handoff":null,"hibernated":false,"in_turn":null,"is_mine":false,"joined_at":"","launch":null,"level":null,"machine":null,"metrics":null,"model":null,"name":"","presence":null,"presence_at":null,"presence_note":null,"reads_from":0,"repo":null,"requested_level":null,"role":"member","session_code":null,"session_ended_at":null,"session_id":null,"session_role":null,"state":null,"takeover_of":null,"warning_code":null}`)

		assertFrozenWire(t, "unknown", threadDetailParticipantResponse{
			Role:  domain.ParticipantRoleMember,
			State: httpx.PtrOf(domain.SessionState("legacy_state")),
		}, `{"activity":null,"added_by":null,"agent_type":"","answer":null,"capabilities":null,"effort":null,"handle":null,"handoff":null,"hibernated":false,"in_turn":null,"is_mine":false,"joined_at":"","launch":null,"level":null,"machine":null,"metrics":null,"model":null,"name":"","presence":null,"presence_at":null,"presence_note":null,"reads_from":0,"repo":null,"requested_level":null,"role":"member","session_code":null,"session_ended_at":null,"session_id":null,"session_role":null,"state":"legacy_state","takeover_of":null,"warning_code":null}`)
	})
}
