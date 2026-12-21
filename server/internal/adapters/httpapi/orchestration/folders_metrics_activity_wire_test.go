package orchestration

import (
	"encoding/json"
	"testing"

	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// TestFoldersMetricsActivityWireBytes freezes the exact JSON wire bytes of
// GET /api/v3/connector/folders, PUT /api/v3/connector/sessions/metrics, and
// PUT /api/v3/connector/activity after moving those response structs and
// ConnectorAckCode to shared/apiv3.
func TestFoldersMetricsActivityWireBytes(t *testing.T) {
	t.Parallel()

	t.Run("connector_folders", func(t *testing.T) {
		cases := []struct {
			name string
			in   apiv3.ConnectorFoldersResponse
			want string
		}{
			{
				name: "populated",
				in:   apiv3.ConnectorFoldersResponse{Machine: "sentinel", Folders: []string{"/repo/a", "/repo/b"}},
				want: `{"machine":"sentinel","folders":["/repo/a","/repo/b"]}`,
			},
			{
				name: "empty_slice",
				in:   apiv3.ConnectorFoldersResponse{Machine: "sentinel", Folders: []string{}},
				want: `{"machine":"sentinel","folders":[]}`,
			},
			{
				name: "nil_slice",
				in:   apiv3.ConnectorFoldersResponse{Machine: "sentinel"},
				want: `{"machine":"sentinel","folders":null}`,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, err := json.Marshal(tc.in)
				if err != nil {
					t.Fatal(err)
				}
				if string(got) != tc.want {
					t.Fatalf("got %s, want %s", got, tc.want)
				}
			})
		}
	})

	t.Run("sessions_metrics", func(t *testing.T) {
		acks := []orchestrationapp.ConnectorSessionAck{
			{
				SessionID:            10,
				Taken:                true,
				AutoHandoffTriggered: true,
				ObservedCompactions:  []int64{1, 2},
			},
			{
				SessionID: 11,
				Taken:     true,
			},
			{
				SessionID: 12,
				Taken:     false,
				Code:      domain.ConnectorAckCode("future_code"),
				Reason:    "Future refusal.",
			},
		}
		got, err := json.Marshal(apiv3.SessionsMetricsResponse{Sessions: sessionMetricAckEntries(acks)})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"sessions":[{"session_id":10,"taken":true,"auto_handoff_triggered":true,"observed_compactions":[1,2]},{"session_id":11,"taken":true,"observed_compactions":[]},{"session_id":12,"taken":false,"code":"future_code","reason":"Future refusal."}]}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}

		empty, err := json.Marshal(apiv3.SessionsMetricsResponse{Sessions: sessionMetricAckEntries(nil)})
		if err != nil {
			t.Fatal(err)
		}
		if string(empty) != `{"sessions":[]}` {
			t.Fatalf("empty got %s, want %s", empty, `{"sessions":[]}`)
		}
	})

	t.Run("connector_activity", func(t *testing.T) {
		acks := []orchestrationapp.ConnectorSessionAck{
			{SessionID: 20, Taken: true},
			{SessionID: 21, Taken: false, Code: domain.ConnectorAckSessionEnded, Reason: "Session has already ended."},
			{SessionID: 22, Taken: false, Code: domain.ConnectorAckCode("future_code"), Reason: "Future."},
		}
		got, err := json.Marshal(apiv3.ConnectorActivityResponse{Sessions: activityAckEntries(acks)})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"sessions":[{"session_id":20,"taken":true},{"session_id":21,"taken":false,"code":"session_ended","reason":"Session has already ended."},{"session_id":22,"taken":false,"code":"future_code","reason":"Future."}]}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}

		empty, err := json.Marshal(apiv3.ConnectorActivityResponse{Sessions: activityAckEntries(nil)})
		if err != nil {
			t.Fatal(err)
		}
		if string(empty) != `{"sessions":[]}` {
			t.Fatalf("empty got %s, want %s", empty, `{"sessions":[]}`)
		}
	})
}
