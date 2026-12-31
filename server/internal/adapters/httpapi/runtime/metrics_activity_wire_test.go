package runtime

import (
	"encoding/json"
	"testing"

	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// TestMetricsActivityWireBytes freezes the exact JSON of the metrics and activity answers.
func TestMetricsActivityWireBytes(t *testing.T) {
	t.Parallel()

	t.Run("sessions_metrics", func(t *testing.T) {
		acks := []runtimeapp.ConnectorSessionAck{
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
		acks := []runtimeapp.ConnectorSessionAck{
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
