package domain

import (
	"strings"
	"testing"
)

func TestLaunchedToolChange(t *testing.T) {
	cases := []struct {
		name   string
		params string
		pred   string
		want   string
	}{
		{"other tool", `{"tool":"opencode"}`, "claude", "opencode"},
		{"same tool", `{"tool":"claude"}`, "claude", ""},
		{"no tool", `{}`, "claude", ""},
		{"invalid json", `{`, "claude", ""},
		{"empty", ``, "claude", ""},
	}
	for _, c := range cases {
		if got := LaunchedToolChange([]byte(c.params), c.pred); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

// A successor launched on another tool is accepted on the same machine and
// project, and still refused elsewhere.
func TestCheckHandoffAttachmentLaunchedOnAnotherTool(t *testing.T) {
	tool := LaunchedToolChange([]byte(`{"tool":"opencode"}`), "claude")
	if r := CheckHandoffAttachment(1, 2, 7, 7, "r", "r", tool); r != "" {
		t.Fatalf("same machine and project must be accepted, got %q", r)
	}
	if r := CheckHandoffAttachment(1, 2, 7, 8, "r", "r", tool); r == "" {
		t.Fatal("another machine must be refused")
	}
	if r := CheckHandoffAttachment(1, 2, 7, 7, "r", "other", tool); r == "" {
		t.Fatal("another project must be refused")
	}
	same := LaunchedToolChange([]byte(`{"tool":"claude"}`), "claude")
	if r := CheckHandoffAttachment(1, 2, 7, 7, "r", "r", same); r == "" {
		t.Fatal("same tool under another agent must be refused")
	}
}

func TestHandoffLineLateSuccessorPredecessorEnded(t *testing.T) {
	if l := HandoffLineLateSuccessor("a#1", true); strings.Contains(l, "stays in place") {
		t.Fatalf("ended predecessor must not stay in place: %q", l)
	}
	if l := HandoffLineLateSuccessor("a#1", false); !strings.Contains(l, "stays in place") {
		t.Fatalf("live predecessor stays in place: %q", l)
	}
}
