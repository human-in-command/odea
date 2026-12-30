package domain

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestValidateLastingKnowledge(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		text    string
		wantErr bool
	}{
		{"empty", "", false},
		{"whitespace only", "   ", false},
		{"one line", "Decisions: docs/decisions. Tasks: the team's tracker.", false},
		{"300 ASCII runes", strings.Repeat("a", 300), false},
		{"300 multi-byte runes", strings.Repeat("é", 300), false},
		{"300 runes surrounded by spaces", "  " + strings.Repeat("ß", 300) + "  ", false},
		{"301 ASCII runes", strings.Repeat("a", 301), true},
		{"301 multi-byte runes", strings.Repeat("é", 301), true},
		{"line feed inside", "Decisions in docs\nTasks in the tracker", true},
		{"carriage return inside", "Decisions in docs\rTasks in the tracker", true},
		{"CRLF inside", "Decisions in docs\r\nTasks in the tracker", true},
		{"trailing line feed is trimmed", "Decisions in docs\n", false},
		{"trailing carriage return LF is trimmed", "Decisions in docs\r\n", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := ValidateLastingKnowledge(tc.text)
			if !tc.wantErr {
				if got != nil {
					t.Fatalf("ValidateLastingKnowledge(%q) = %v, want nil", tc.text, got)
				}
				return
			}
			if got == nil {
				t.Fatalf("ValidateLastingKnowledge(%q) = nil, want a refusal", tc.text)
			}
			if got.Code != apiv3.CodeInvalidField {
				t.Fatalf("code = %q, want %q", got.Code, apiv3.CodeInvalidField)
			}
			if len(got.Fields) != 1 || got.Fields[0].Name != "lasting_knowledge" {
				t.Fatalf("fields = %+v, want one problem on lasting_knowledge", got.Fields)
			}
		})
	}
}

func TestResolveLastingKnowledge(t *testing.T) {
	t.Parallel()

	empty := ""
	replacement := "  Tasks: the team's tracker.  "

	if got := ResolveLastingKnowledge(nil, "Decisions: docs/decisions."); got != "Decisions: docs/decisions." {
		t.Fatalf("absent field kept %q, want the current value", got)
	}
	if got := ResolveLastingKnowledge(&empty, "Decisions: docs/decisions."); got != "" {
		t.Fatalf("explicit empty text kept %q, want it cleared", got)
	}
	if got := ResolveLastingKnowledge(&replacement, "Decisions: docs/decisions."); got != "Tasks: the team's tracker." {
		t.Fatalf("new value resolved to %q, want the trimmed new value", got)
	}
}

func TestComputeSheetDiffLastingKnowledge(t *testing.T) {
	t.Parallel()

	base := &RepositorySheetVersion{Title: "Billing", Mission: "Bill customers"}
	withValue := &RepositorySheetVersion{Title: "Billing", Mission: "Bill customers", LastingKnowledge: "Decisions: docs/decisions."}
	changed := &RepositorySheetVersion{Title: "Billing", Mission: "Bill customers", LastingKnowledge: "Decisions: wiki."}

	if d := ComputeSheetDiff(base, &RepositorySheetVersion{Title: "Billing", Mission: "Bill customers"}); len(d) != 0 {
		t.Fatalf("unchanged field produced diff %+v", d)
	}

	assertOneLastingDiff := func(t *testing.T, diffs []SheetDiffEntry, wantBefore, wantAfter string) {
		t.Helper()
		if len(diffs) != 1 || diffs[0].Field != "lasting_knowledge" {
			t.Fatalf("diff = %+v, want one entry on lasting_knowledge", diffs)
		}
		if got, want := string(diffs[0].Before.Raw()), mustJSON(t, wantBefore); got != want {
			t.Fatalf("before = %s, want %s", got, want)
		}
		if got, want := string(diffs[0].After.Raw()), mustJSON(t, wantAfter); got != want {
			t.Fatalf("after = %s, want %s", got, want)
		}
	}

	t.Run("added", func(t *testing.T) {
		t.Parallel()
		assertOneLastingDiff(t, ComputeSheetDiff(base, withValue), "", "Decisions: docs/decisions.")
	})
	t.Run("modified", func(t *testing.T) {
		t.Parallel()
		assertOneLastingDiff(t, ComputeSheetDiff(withValue, changed), "Decisions: docs/decisions.", "Decisions: wiki.")
	})
	t.Run("cleared", func(t *testing.T) {
		t.Parallel()
		assertOneLastingDiff(t, ComputeSheetDiff(withValue, base), "Decisions: docs/decisions.", "")
	})
}

func TestShowableSheetHidesLastingKnowledge(t *testing.T) {
	t.Parallel()

	const secret = "Decisions: records-folder"
	raw, err := json.Marshal(ProjectShowableSheet(&RepositorySheetVersion{
		Title:            "Billing",
		Mission:          "Bill customers",
		LastingKnowledge: secret,
	}))
	if err != nil {
		t.Fatalf("marshal showable sheet: %v", err)
	}
	if strings.Contains(string(raw), "lasting_knowledge") || strings.Contains(string(raw), secret) {
		t.Fatalf("showable sheet JSON exposes lasting knowledge: %s", raw)
	}
}

func TestFormatWelcomeLastingKnowledge(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		text string
		want string
	}{
		{"empty", "", ""},
		{"whitespace only", " \t ", ""},
		{"value as written", "Decisions: docs/decisions. Tasks: the team's tracker.", "Lasting decisions and tasks go: Decisions: docs/decisions. Tasks: the team's tracker."},
		{"value trimmed", "  Decisions in docs  ", "Lasting decisions and tasks go: Decisions in docs"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := FormatWelcomeLastingKnowledge(tc.text); got != tc.want {
				t.Fatalf("FormatWelcomeLastingKnowledge(%q) = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}

func mustJSON(t *testing.T, val string) string {
	t.Helper()
	b, err := json.Marshal(val)
	if err != nil {
		t.Fatalf("marshal %q: %v", val, err)
	}
	return string(b)
}
