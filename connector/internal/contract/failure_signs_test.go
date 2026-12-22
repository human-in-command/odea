package contract

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

type failureSample struct {
	// Origin: "repository" when the message was already in the tests of this
	// repository, "composed" when it was written around the words of the sign.
	Origin  string `json:"origin"`
	Message string `json:"message"`
}

func failureSamples(t *testing.T) map[string]failureSample {
	t.Helper()
	b, err := os.ReadFile("testdata/failure_samples.json")
	if err != nil {
		t.Fatal(err)
	}
	var samples map[string]failureSample
	if err := json.Unmarshal(b, &samples); err != nil {
		t.Fatal(err)
	}
	return samples
}

func TestEveryFailureSignReadsItsSample(t *testing.T) {
	samples := failureSamples(t)
	used := map[string]bool{}
	for tool, signs := range failureSigns {
		for _, s := range signs {
			sample, ok := samples[s.Sample]
			if !ok {
				t.Errorf("%q %s %q%q: no sample %q", tool, s.Mark, s.Text, s.Code, s.Sample)
				continue
			}
			used[s.Sample] = true
			if (s.Text == "") == (s.Code == "") {
				t.Errorf("%q %s: a sign is a text or a code (%q, %q)", tool, s.Mark, s.Text, s.Code)
			}
			// a code comes with the answer, not in the words: its sample only
			// shows the failure it goes with
			if s.Code != "" {
				got, found := ReadFailureSign(tool, s.Mark, "", s.Code)
				if !found || got.Kind != s.Kind {
					t.Errorf("%q %s: code %q not read (%+v)", tool, s.Mark, s.Code, got)
				}
				continue
			}
			if !s.in(sample.Message, strings.ToLower(sample.Message)) {
				t.Errorf("%q %s: %q is not in its sample %q", tool, s.Mark, s.Text, sample.Message)
			}
			if _, found := ReadFailureSign(tool, s.Mark, sample.Message); !found {
				t.Errorf("%q %s: sample %q not read", tool, s.Mark, sample.Message)
			}
		}
	}
	for id, s := range samples {
		if !used[id] {
			t.Errorf("sample %q goes with no sign", id)
		}
		if s.Origin != "repository" && s.Origin != "composed" {
			t.Errorf("sample %q: origin %q", id, s.Origin)
		}
	}
}

func TestMatchingFailureCodeIsAnsweredBeforeText(t *testing.T) {
	s, found := ReadFailureSign("vibe", MarkRefusal, "rate limit exceeded", "1300")
	if !found || s.Code != "1300" {
		t.Fatalf("code first: %+v %v", s, found)
	}
	s, found = ReadFailureSign("vibe", MarkRefusal, "rate limit exceeded", "500")
	if !found || s.Text != "rate limit" || s.Kind != apiv3.TurnFailureQuota {
		t.Fatalf("no matching code, the text is read: %+v %v", s, found)
	}
}

func TestUnmatchedFailureStaysUnknown(t *testing.T) {
	const msg = "the tool stopped for a reason nobody has seen"
	for tool := range failureSigns {
		for _, m := range []SignMark{MarkRefusal, MarkLasting, MarkBusy, MarkUnavailable, MarkModelGone,
			MarkSignedOut, MarkNames429, MarkWindowHours, MarkWindowDay, MarkWindowCycle} {
			if s, found := ReadFailureSign(tool, m, msg, "0", ""); found {
				t.Errorf("%q %s: %+v", tool, m, s)
			}
		}
	}
	if k := ClassifyFailure(msg); k != apiv3.TurnFailureOther {
		t.Errorf("kind %q", k)
	}
}
