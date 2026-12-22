package claude

import (
	"errors"
	"testing"
)

func TestResumeFailure(t *testing.T) {
	cases := []struct {
		name         string
		res          bgResume
		reason, said string
	}{
		{"started", bgResume{fresh: "0402dac4"}, "", ""},
		{"command not run", bgResume{err: errors.New("boom"), code: 1}, "claude --bg --resume : " + ErrorName(errors.New("boom")), ""},
		{"non-zero code", bgResume{code: 2, output: "no", fresh: "0402dac4"}, "claude --bg --resume (code 2)", "no"},
		{"no job announced", bgResume{output: "hello"}, "claude --bg --resume (code 0)", "hello"},
	}
	for _, c := range cases {
		if reason, said := resumeFailure(c.res); reason != c.reason || said != c.said {
			t.Errorf("%s: %q / %q", c.name, reason, said)
		}
	}
}

func TestResumeMarker(t *testing.T) {
	body := "the message body that was carried to the conversation"
	if got, want := resumeMarker(resumeHeader+body), markerOf(body); got != want {
		t.Errorf("after the header: got %q, want %q", got, want)
	}
	if got, want := resumeMarker(resumeHeader), markerOf(resumeHeader); got != want {
		t.Errorf("header alone: got %q, want %q", got, want)
	}
}
