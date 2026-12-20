package apiv3

import (
	"encoding/json"
	"testing"
)

func TestConnectorAckCodeClosedList(t *testing.T) {
	t.Parallel()

	for _, c := range AllConnectorAckCodes() {
		if !c.Valid() {
			t.Fatalf("AllConnectorAckCodes entry %q failed Valid()", c)
		}
	}
	if ConnectorAckCode("ok").Valid() {
		t.Fatal("unknown ConnectorAckCode reported valid")
	}
}

func TestConnectorBatchPreservesUnknownAckCodes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		raw  string
		new  func() any
	}{
		{
			name: "connector_folders",
			raw:  `{"machine":"sentinel","folders":["/repo/a"]}`,
			new:  func() any { return &ConnectorFoldersResponse{} },
		},
		{
			name: "sessions_metrics",
			raw:  `{"sessions":[{"session_id":1,"taken":true,"auto_handoff_triggered":true,"observed_compactions":[]},{"session_id":2,"taken":false,"code":"future_code","reason":"Future"}]}`,
			new:  func() any { return &SessionsMetricsResponse{} },
		},
		{
			name: "connector_activity",
			raw:  `{"sessions":[{"session_id":1,"taken":true},{"session_id":2,"taken":false,"code":"future_code","reason":"Future"}]}`,
			new:  func() any { return &ConnectorActivityResponse{} },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dst := tc.new()
			if err := json.Unmarshal([]byte(tc.raw), dst); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			got, err := json.Marshal(dst)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(got) != tc.raw {
				t.Fatalf("round-trip bytes:\n got %s\nwant %s", got, tc.raw)
			}
		})
	}
}
