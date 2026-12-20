package apiv3

import (
	"encoding/json"
	"testing"
)

func TestSessionClosedLists(t *testing.T) {
	t.Parallel()

	for _, m := range AllWakeModes() {
		if !m.Valid() {
			t.Fatalf("AllWakeModes entry %q failed Valid()", m)
		}
	}
	if WakeMode("other").Valid() {
		t.Fatal("unknown WakeMode reported valid")
	}

	for _, s := range AllPresenceStates() {
		if !s.Valid() {
			t.Fatalf("AllPresenceStates entry %q failed Valid()", s)
		}
	}
	if PresenceState("offline").Valid() {
		t.Fatal("unknown PresenceState reported valid")
	}

	for _, r := range AllRelaunchStates() {
		if !r.Valid() {
			t.Fatalf("AllRelaunchStates entry %q failed Valid()", r)
		}
	}
	if RelaunchState("pending").Valid() {
		t.Fatal("unknown RelaunchState reported valid")
	}
}

func TestSessionPreservesUnknownClosedValuesAndNullStates(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		raw  string
	}{
		{
			name: "absent_optionals_unknown_enums",
			raw:  `{"id":1,"session_id":1,"code":"c1","handle":"h","name":"n","agent_type":"claude","adapter":"claude","session_key":null,"pid":null,"machine":"m","repo":"/r","role":"dev","wake_mode":"future_wake","relaunch_state":"future_relaunch","started_at":"t0","last_seen_at":"t1"}`,
		},
		{
			name: "null_optionals",
			raw:  `{"id":2,"session_id":2,"code":"c2","handle":"h","name":"n","agent_type":"claude","adapter":"claude","session_key":null,"pid":null,"machine":"m","repo":"/r","role":"dev","wake_mode":"poll","relaunch_state":"none","started_at":"t0","last_seen_at":"t1","deliverer":null,"measured_at":null,"presence":null,"presence_note":null,"presence_at":null}`,
		},
		{
			name: "present_optionals_with_unknown_presence",
			raw:  `{"id":3,"session_id":3,"code":"c3","handle":"h","name":"n","agent_type":"claude","adapter":"claude","session_key":"sk","pid":99,"machine":"m","repo":"/r","role":"dev","wake_mode":"push","relaunch_state":"restarted","started_at":"t0","last_seen_at":"t1","task_contract":{"a":1},"deliverer":"connector","measured_at":"t2","presence":"future_presence","presence_note":"note","presence_at":"t3"}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var s Session
			if err := json.Unmarshal([]byte(tc.raw), &s); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			got, err := json.Marshal(s)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(got) != tc.raw {
				t.Fatalf("round-trip bytes:\n got %s\nwant %s", got, tc.raw)
			}
		})
	}
}
