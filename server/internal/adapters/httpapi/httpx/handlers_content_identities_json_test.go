package httpx

import (
	"encoding/json"
	"testing"

	"odea/server/internal/domain"
)

func actorIdentityFixtures() map[string]domain.ActorIdentity {
	i64 := func(v int64) *int64 { return &v }
	return map[string]domain.ActorIdentity{
		"plain":        {AgentID: 1, Name: "agent-a", Machine: "m1", AgentType: "claude", Repo: "odea", SessionID: i64(7), SessionCode: "c1", SessionRole: "lead"},
		"name_only":    {Name: "solo", AgentType: "human"},
		"empty":        {},
		"external_min": {Name: "Ext", AgentType: "claude", External: true},
		"external_full": {
			AgentID: 2, Name: "Outside", Machine: "hidden", AgentType: "codex", Repo: "hidden", SessionID: i64(9), SessionCode: "hidden", SessionRole: "worker",
			External: true, PublicNameSource: "owner", OwnerDisplayName: "Pat", PublicRef: "ref-1",
		},
		"external_no_name": {AgentType: "claude", External: true, OwnerDisplayName: "Pat"},
	}
}

// TestActorIdentityJSONWireShape pins the actor identity object on the wire, for
// an internal actor and each external case. The expected strings were produced
// by the map-based encoder before the identity became a typed struct.
func TestActorIdentityJSONWireShape(t *testing.T) {
	want := map[string]string{
		"empty":            "{\"agent_type\":\"\",\"handle\":\"\",\"machine\":\"\",\"name\":\"\",\"repo\":\"\",\"session_code\":\"\",\"session_id\":null,\"session_role\":\"\"}",
		"external_full":    "{\"agent_type\":\"codex\",\"display_name\":\"Outside\",\"external\":true,\"handle\":null,\"machine\":null,\"name\":\"Outside\",\"owner_display_name\":\"Pat\",\"public_name_source\":\"owner\",\"ref\":\"ref-1\",\"repo\":null,\"session_code\":null,\"session_id\":9,\"session_role\":\"worker\"}",
		"external_min":     "{\"agent_type\":\"claude\",\"display_name\":\"Ext\",\"external\":true,\"handle\":null,\"machine\":null,\"name\":\"Ext\",\"repo\":null,\"session_code\":null,\"session_id\":null,\"session_role\":\"\"}",
		"external_no_name": "{\"agent_type\":\"claude\",\"display_name\":\"\",\"external\":true,\"handle\":null,\"machine\":null,\"name\":\"\",\"owner_display_name\":\"Pat\",\"repo\":null,\"session_code\":null,\"session_id\":null,\"session_role\":\"\"}",
		"name_only":        "{\"agent_type\":\"human\",\"handle\":\"solo\",\"machine\":\"\",\"name\":\"solo\",\"repo\":\"\",\"session_code\":\"\",\"session_id\":null,\"session_role\":\"\"}",
		"plain":            "{\"agent_type\":\"claude\",\"handle\":\"agent-a@m1\",\"machine\":\"m1\",\"name\":\"agent-a\",\"repo\":\"odea\",\"session_code\":\"c1\",\"session_id\":7,\"session_role\":\"lead\"}",
	}
	for name, in := range actorIdentityFixtures() {
		raw, err := json.Marshal(ActorIdentityToJSON(in))
		if err != nil {
			t.Fatalf("%s: marshal: %v", name, err)
		}
		if string(raw) != want[name] {
			t.Errorf("%s: identity JSON changed\n got: %s\nwant: %s", name, raw, want[name])
		}
	}
}
