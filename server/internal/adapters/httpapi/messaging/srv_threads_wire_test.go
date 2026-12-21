package messaging

import (
	"testing"
)

func TestSrvThreadsRenameWireParity(t *testing.T) {
	t.Parallel()

	sysID := int64(777)
	cases := []struct {
		name  string
		old   string
		new   string
		goal  string
		sysID *int64
	}{
		{"unchanged_empty_goal", "Old", "Old", "", nil},
		{"renamed_with_html_chars", "A < B & C", "D & E < F", "Goal <1> & 2", &sysID},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			beforeResp := map[string]any{
				"goal":    tc.goal,
				"id":      int64(51),
				"renamed": tc.sysID != nil,
				"state":   "open",
				"subject": tc.new,
			}
			if tc.sysID != nil {
				beforeResp["system_message_id"] = *tc.sysID
			}
			afterResp := threadRenameResponse{
				Goal:            tc.goal,
				ID:              51,
				Renamed:         tc.sysID != nil,
				State:           "open",
				Subject:         tc.new,
				SystemMessageID: tc.sysID,
			}
			assertSameJSONValue(t, tc.name, beforeResp, afterResp)
			if b, a := wireBytes(t, beforeResp), wireBytes(t, afterResp); b != a {
				t.Errorf("%s: response bytes mismatch:\nbefore: %s\n after: %s", tc.name, b, a)
			}
		})
	}
}
