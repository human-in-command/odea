package domain

import "testing"

func TestFormatDeliveryRequestTarget(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name             string
		agentName        string
		machine          string
		agentType        string
		sessionCode      string
		ownerDisplayName string
		publicName       string
		external         bool
		want             string
	}{
		{
			name:        "same_owner_agent_with_session",
			agentName:   "claude",
			machine:     "host-a",
			agentType:   "claude-code",
			sessionCode: "ab12",
			want:        "claude@host-a#ab12",
		},
		{
			name:      "same_owner_agent_without_session",
			agentName: "codex",
			machine:   "host-b",
			agentType: "codex",
			want:      "codex@host-b",
		},
		{
			name:      "same_owner_human",
			agentName: "alice",
			machine:   "odea",
			agentType: "human",
			want:      "alice@odea",
		},
		{
			name:             "cross_owner_with_public_sheet_name",
			agentName:        "secret-repo",
			machine:          "private-laptop",
			agentType:        "claude-code",
			sessionCode:      "xy99",
			ownerDisplayName: "Alice",
			publicName:       "Backend · Claude",
			external:         true,
			want:             "Backend · Claude",
		},
		{
			name:             "cross_owner_fallback_masks_handle_and_code",
			agentName:        "secret-repo",
			machine:          "private-laptop",
			agentType:        "codex",
			sessionCode:      "xy99",
			ownerDisplayName: "Alice",
			external:         true,
			want:             "agent of Alice · Codex",
		},
		{
			name:      "cross_owner_human_keeps_handle",
			agentName: "alice",
			machine:   "odea",
			agentType: "human",
			external:  true,
			want:      "alice@odea",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := FormatDeliveryRequestTarget(
				tc.agentName, tc.machine, tc.agentType, tc.sessionCode,
				tc.ownerDisplayName, tc.publicName, tc.external,
			)
			if got != tc.want {
				t.Fatalf("FormatDeliveryRequestTarget() = %q, want %q", got, tc.want)
			}
		})
	}
}
