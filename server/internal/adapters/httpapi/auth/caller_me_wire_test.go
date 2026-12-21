package auth

import (
	"encoding/json"
	"testing"

	"odea/shared/apiv3"
)

// TestCallerMeWireBytes freezes the JSON bytes emitted by GET /api/v3/me.
func TestCallerMeWireBytes(t *testing.T) {
	cases := []struct {
		name string
		in   apiv3.CallerMeResponse
		want string
	}{
		{
			name: "without_code",
			in: apiv3.CallerMeResponse{
				AgentID:   1,
				AgentName: "louis",
				Handle:    "louis@odea",
				Kind:      apiv3.ActorOperator,
				Login:     "louis",
				Machine:   "odea",
				MachineID: 2,
				SessionID: 0,
				UserID:    3,
			},
			want: `{"agent_id":1,"agent_name":"louis","handle":"louis@odea","kind":"operator","login":"louis","machine":"odea","machine_id":2,"session_id":0,"user_id":3}`,
		},
		{
			name: "session_with_code",
			in: apiv3.CallerMeResponse{
				AgentID:   10,
				AgentName: "odea-gemini",
				Code:      "aqyqn",
				Handle:    "odea-gemini@sentinel",
				Kind:      apiv3.ActorSession,
				Login:     "louis",
				Machine:   "sentinel",
				MachineID: 5,
				SessionID: 7931,
				UserID:    3,
			},
			want: `{"agent_id":10,"agent_name":"odea-gemini","code":"aqyqn","handle":"odea-gemini@sentinel","kind":"session","login":"louis","machine":"sentinel","machine_id":5,"session_id":7931,"user_id":3}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := json.Marshal(tc.in)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Fatalf("bytes changed:\n got %s\nwant %s", got, tc.want)
			}
		})
	}
}
