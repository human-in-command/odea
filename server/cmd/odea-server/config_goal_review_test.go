package main

import "testing"

func TestParseConfigGoalReviewRefuseAt(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		env     string
		args    []string
		want    int
		wantErr bool
	}{
		{env: "", want: 10},
		{env: "0", want: 0},
		{env: "25", want: 25},
		{env: "25", args: []string{"--goal-review-refuse-at=3"}, want: 3},
		{env: "-1", wantErr: true},
		{env: "ten", wantErr: true},
	} {
		cfg, err := parseConfig(tc.args, func(key string) string {
			if key == "ODEA_GOAL_REVIEW_REFUSE_AT" {
				return tc.env
			}
			return ""
		})
		if (err != nil) != tc.wantErr || cfg.GoalReviewRefuseAt != tc.want {
			t.Errorf("env %q args %v: got %d, %v, want %d, error %v", tc.env, tc.args, cfg.GoalReviewRefuseAt, err, tc.want, tc.wantErr)
		}
	}
}
