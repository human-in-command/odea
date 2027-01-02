package domain

import "testing"

func TestForYouBadge(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   ForYouBadgeCounts
		want int
	}{
		{
			name: "empty",
			in:   ForYouBadgeCounts{},
			want: 0,
		},
		{
			name: "all buckets summed",
			in: ForYouBadgeCounts{
				Questions:              3,
				AutoDepartingQuestions: 1,
				Decks:                  2,
				Compactions:            1,
				JoinRequests:           1,
				AbandonedHandoffs:      1,
				Permissions:            2,
				Disconnections:         1,
				ProjectAlerts:          1,
				NewLogins:              1,
				Enrollments:            1,
				FactorChanges:          1,
				PendingAgentInvites:    1,
				GatewayProposals:       1,
				LaunchConsents:         1,
				UnapprovedRepositories: 2,
			},
			want: 19,
		},
		{
			name: "background and auto-departing questions stay out",
			in: ForYouBadgeCounts{
				Questions:              4,
				AutoDepartingQuestions: 1,
				BackgroundQuestions:    2,
			},
			want: 1,
		},
		{
			name: "requests about structures counted",
			in:   ForYouBadgeCounts{StructureRequests: 2},
			want: 2,
		},
		{
			name: "session ends counted once they wait for the owner or stalled",
			in: ForYouBadgeCounts{
				SessionEnds: 2,
			},
			want: 2,
		},
		{
			name: "secrets waiting for the owner's agreement counted",
			in: ForYouBadgeCounts{
				SecretApprovals: 3,
			},
			want: 3,
		},
		{
			name: "agreements that wait for the owner counted",
			in: ForYouBadgeCounts{
				Agreements: 2,
			},
			want: 2,
		},
		{
			name: "only auto departing question",
			in: ForYouBadgeCounts{
				Questions:              1,
				AutoDepartingQuestions: 1,
			},
			want: 0,
		},
		{
			name: "auto departing exceeds questions does not reduce other buckets",
			in: ForYouBadgeCounts{
				Questions:              1,
				AutoDepartingQuestions: 3,
				UnapprovedRepositories: 2,
			},
			want: 2,
		},
		{
			name: "negative counts clamp to zero",
			in: ForYouBadgeCounts{
				Decks: -1,
			},
			want: 0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ForYouBadge(tc.in); got != tc.want {
				t.Errorf("ForYouBadge(%+v) = %d, want %d", tc.in, got, tc.want)
			}
		})
	}
}
