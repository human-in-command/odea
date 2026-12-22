package main

import (
	"encoding/json"
	"odea/connector/internal/testhome"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/connector/internal/state"
)

func TestSetMarkFormatAndUnsubscribed(t *testing.T) {
	home := t.TempDir()
	testhome.Set(t, home)

	for _, tc := range []struct {
		name           string
		key            string
		wantSubstring  string
		forbidRawChars bool
	}{
		{"ascii key", "sess-abc-123", `"session_key":"sess-abc-123"`, false},
		{"non-ascii and html chars", "clé-été-🚀-a<b>&c", `\u00e9`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			setMark(tc.key, &out)
			if !state.Unsubscribed(tc.key) {
				t.Fatalf("state.Unsubscribed(%q) = false after setMark", tc.key)
			}
			markPath := filepath.Join(state.OffDir(), state.Safe(tc.key))
			raw, err := os.ReadFile(markPath)
			if err != nil {
				t.Fatalf("read mark %s: %v", markPath, err)
			}
			for i, b := range raw {
				if b >= 0x7f {
					t.Fatalf("non-ASCII byte at %d (%#x) in %q", i, b, raw)
				}
			}
			s := string(raw)
			if !strings.Contains(s, tc.wantSubstring) {
				t.Fatalf("mark %s missing %s", s, tc.wantSubstring)
			}
			if tc.forbidRawChars && !strings.Contains(s, "a<b>&c") {
				t.Fatalf("mark %s unexpectedly escaped HTML chars", s)
			}
			if tc.forbidRawChars && !strings.Contains(s, `\ud83d\ude80`) {
				t.Fatalf("mark %s missing surrogate pair for emoji", s)
			}
			if strings.Index(s, `"session_key"`) >= strings.Index(s, `"by"`) ||
				strings.Index(s, `"by"`) >= strings.Index(s, `"when"`) {
				t.Fatalf("unexpected key order in %s", s)
			}
			var decoded offMarkRecord
			if err := json.Unmarshal(raw, &decoded); err != nil {
				t.Fatalf("unmarshal mark %s: %v", s, err)
			}
			if decoded.SessionKey != tc.key || decoded.By != "odea off" {
				t.Fatalf("decoded = %+v, want key=%q by=\"odea off\"", decoded, tc.key)
			}
			if _, err := time.Parse("2006-01-02T15:04:05Z", decoded.When); err != nil {
				t.Fatalf("invalid timestamp %q: %v", decoded.When, err)
			}
			var rmOut strings.Builder
			if code := removeMark(tc.key, &rmOut); code != grammar.OK {
				t.Fatalf("removeMark exit %d: %s", code, rmOut.String())
			}
			if state.Unsubscribed(tc.key) {
				t.Fatalf("state.Unsubscribed(%q) = true after removeMark", tc.key)
			}
		})
	}
}

func TestOffSocketReplyWireFormat(t *testing.T) {
	full, err := local.NewResponse(struct {
		Code               int    `json:"code"`
		Output             string `json:"output"`
		Delivery           string `json:"delivery"`
		Detachment         string `json:"detachment"`
		SessionKey         string `json:"session_key"`
		RepositoryQuestion string `json:"repository_question"`
	}{
		Code:               0,
		Output:             "",
		Delivery:           "delivery stopped for session 42 (nothing was dropped off).",
		Detachment:         "Odea session 42 detached: no more wake-ups for it.",
		SessionKey:         "sess-42",
		RepositoryQuestion: "keep tracking?",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	var got offSocketReply
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Delivery == nil || *got.Delivery != "delivery stopped for session 42 (nothing was dropped off)." ||
		got.Detachment != "Odea session 42 detached: no more wake-ups for it." ||
		got.SessionKey != "sess-42" || got.RepositoryQuestion != "keep tracking?" {
		t.Fatalf("unexpected offSocketReply: %+v", got)
	}

	simple, err := local.NewResponse(struct {
		Code   int    `json:"code"`
		Output string `json:"output"`
	}{
		Code:   1,
		Output: "refusal unknown_session",
	})
	if err != nil {
		t.Fatal(err)
	}
	simpleRaw, err := json.Marshal(simple)
	if err != nil {
		t.Fatal(err)
	}
	var gotSimple offSocketReply
	if err := json.Unmarshal(simpleRaw, &gotSimple); err != nil {
		t.Fatal(err)
	}
	if gotSimple.Delivery != nil {
		t.Fatalf("expected nil Delivery on simple refusal, got %q", *gotSimple.Delivery)
	}
}
