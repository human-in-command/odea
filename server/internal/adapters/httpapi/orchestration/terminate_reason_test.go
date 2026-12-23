package orchestration

import "testing"

// The single terminate route keeps the closing comment the screen types: the UI sends
// `comment`, as the batch route reads it. The public route keeps reading `reason`.
func TestTerminateReasonKeepsTheTypedComment(t *testing.T) {
	cases := map[string]struct {
		body terminateBody
		want string
	}{
		"ui comment":          {terminateBody{Comment: "fin de tâche"}, "fin de tâche"},
		"public reason":       {terminateBody{Reason: "done"}, "done"},
		"reason wins if both": {terminateBody{Reason: "done", Comment: "ignored"}, "done"},
		"neither":             {terminateBody{}, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := terminateReasonOf(tc.body); got != tc.want {
				t.Fatalf("terminateReasonOf(%+v) = %q, want %q", tc.body, got, tc.want)
			}
		})
	}
}
