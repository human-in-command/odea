package apiv3

import (
	"encoding/json"
	"testing"
)

func TestIdentityClosedLists(t *testing.T) {
	t.Parallel()

	for _, k := range AllActorKinds() {
		if !k.Valid() {
			t.Fatalf("AllActorKinds entry %q failed Valid()", k)
		}
	}
	if ActorKind("other").Valid() {
		t.Fatal("unknown ActorKind reported valid")
	}

	for _, d := range AllMessageDisplays() {
		if !d.Valid() {
			t.Fatalf("AllMessageDisplays entry %q failed Valid()", d)
		}
	}
	if MessageDisplay("compact").Valid() {
		t.Fatal("unknown MessageDisplay reported valid")
	}
}

func TestIdentityWireRoundTrip(t *testing.T) {
	t.Parallel()

	t.Run("caller_me_unknown_kind", func(t *testing.T) {
		raw := `{"agent_id":1,"agent_name":"a","code":"c1","handle":"a@m","kind":"future_kind","login":"u","machine":"m","machine_id":2,"session_id":3,"user_id":4}`
		var me CallerMeResponse
		if err := json.Unmarshal([]byte(raw), &me); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if me.Kind != ActorKind("future_kind") {
			t.Fatalf("Kind = %q, want %q", me.Kind, "future_kind")
		}
		got, err := json.Marshal(me)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if string(got) != raw {
			t.Fatalf("round-trip:\n got %s\nwant %s", got, raw)
		}
	})

	t.Run("display_preference_unknown_display", func(t *testing.T) {
		raw := `{"display":"future_display"}`
		var disp DisplayPreferenceResponse
		if err := json.Unmarshal([]byte(raw), &disp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if disp.Display != MessageDisplay("future_display") {
			t.Fatalf("Display = %q, want %q", disp.Display, "future_display")
		}
		got, err := json.Marshal(disp)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if string(got) != raw {
			t.Fatalf("round-trip:\n got %s\nwant %s", got, raw)
		}
	})

	t.Run("actor_identity_internal", func(t *testing.T) {
		raw := `{"agent_type":"claude","handle":"a@m","machine":"m","name":"a","repo":"odea","session_code":"c1","session_id":7,"session_role":"dev"}`
		var id ActorIdentity
		if err := json.Unmarshal([]byte(raw), &id); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		got, err := json.Marshal(id)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if string(got) != raw {
			t.Fatalf("round-trip:\n got %s\nwant %s", got, raw)
		}
	})

	t.Run("agent_identity_owned", func(t *testing.T) {
		raw := `{"account_label":"pro","agent_type":"claude","handle":"a@m","machine":"m","model":"sonnet","name":"a","provider":"anthropic","repo":"odea","session_code":"c1","session_id":7,"session_role":"dev","tool_account_id":12}`
		var id AgentIdentity
		if err := json.Unmarshal([]byte(raw), &id); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		got, err := json.Marshal(id)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if string(got) != raw {
			t.Fatalf("round-trip:\n got %s\nwant %s", got, raw)
		}
	})
}
