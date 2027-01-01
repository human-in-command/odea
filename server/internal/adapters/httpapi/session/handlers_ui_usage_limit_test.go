package session

import "testing"

func TestLimitUsageSessions(t *testing.T) {
	t.Parallel()

	items := make([]uiUsageSessionItem, 5)
	for i := range items {
		items[i].ID = int64(i + 1)
	}

	cases := []struct {
		name        string
		limit       int
		wantShown   int
		wantOmitted int
	}{
		{"under the limit keeps everything", 8, 5, 0},
		{"exactly the limit keeps everything", 5, 5, 0},
		{"over the limit keeps the first rows in order", 2, 2, 3},
		{"zero limit keeps nothing", 0, 0, 5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			shown, omitted := limitUsageSessions(items, tc.limit)
			if len(shown) != tc.wantShown || omitted != tc.wantOmitted {
				t.Fatalf("limitUsageSessions(len=5, %d) = (%d, %d), want (%d, %d)",
					tc.limit, len(shown), omitted, tc.wantShown, tc.wantOmitted)
			}
			if len(shown) > 0 && shown[0].ID != 1 {
				t.Fatalf("first row = %d, want the first in the screen order", shown[0].ID)
			}
		})
	}
}
