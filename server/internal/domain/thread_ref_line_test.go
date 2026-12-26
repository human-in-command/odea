package domain

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestThreadRefLineNamesTheThread(t *testing.T) {
	got := ThreadRefLine("Invited to ", "Release checklist", 42, "")
	if want := `Invited to "Release checklist" (thread #42)`; got != want {
		t.Fatalf("ThreadRefLine = %q, want %q", got, want)
	}
}

// A subject as long as the line may be loses its own end, never the closing
// quote nor the code: the reader must keep the name and where to open it.
func TestThreadRefLineShortensTheSubjectNotTheLine(t *testing.T) {
	subject := strings.Repeat("a very long thread subject ", 10) // 280 runes
	for _, tc := range []struct {
		name   string
		before string
		after  string
	}{
		{"invitation", "Invited to ", ""},
		{"approval", "Approved for ", ""},
		{"filing", "alice@host filed 3 document(s) in ", "."},
	} {
		line := ThreadRefLine(tc.before, subject, 42, tc.after)
		if n := utf8.RuneCountInString(line); n > ThreadRefLineMax {
			t.Errorf("%s: %d runes, want <= %d: %q", tc.name, n, ThreadRefLineMax, line)
		}
		if !strings.Contains(line, "…") {
			t.Errorf("%s: subject not shortened: %q", tc.name, line)
		}
		if !strings.HasSuffix(line, "(thread #42)"+tc.after) {
			t.Errorf("%s: lost the code or the tail: %q", tc.name, line)
		}
		if strings.Count(line, `"`) != 2 {
			t.Errorf("%s: lost a quote: %q", tc.name, line)
		}
	}
}

// Exactly at the limit, the subject is kept whole and the line fits.
func TestThreadRefLineKeepsASubjectThatFits(t *testing.T) {
	before, after := "Invited to ", ""
	fixed := utf8.RuneCountInString(before+`"`) + utf8.RuneCountInString(`" (thread #42)`+after)
	subject := strings.Repeat("z", ThreadRefLineMax-fixed)
	line := ThreadRefLine(before, subject, 42, after)
	if n := utf8.RuneCountInString(line); n != ThreadRefLineMax {
		t.Fatalf("line = %d runes, want %d: %q", n, ThreadRefLineMax, line)
	}
	if strings.Contains(line, "…") {
		t.Fatalf("a subject that fits was shortened: %q", line)
	}
}

func TestThreadRefLineCollapsesBlankSpaceAndTakesNoSubject(t *testing.T) {
	if got, want := ThreadRefLine("Invited to ", "  Release \n checklist ", 42, ""), `Invited to "Release checklist" (thread #42)`; got != want {
		t.Errorf("blank space: %q, want %q", got, want)
	}
	if got, want := ThreadRefLine("Invited to ", "", 42, ""), `Invited to "" (thread #42)`; got != want {
		t.Errorf("no subject: %q, want %q", got, want)
	}
}

func TestInvitationBreadcrumbLine(t *testing.T) {
	t.Parallel()
	if got, want := InvitationBreadcrumbLine("Dev #2374", 42, ""), `Invited to "Dev #2374" (thread #42)`; got != want {
		t.Fatalf("empty reason: got %q, want %q", got, want)
	}
	if got, want := InvitationBreadcrumbLine("Dev #2374", 42, "  review   the patch "), `Invited to "Dev #2374" (thread #42) — reason: review the patch`; got != want {
		t.Fatalf("with reason: got %q, want %q", got, want)
	}
	longSubj := strings.Repeat("subject ", 30)
	line := InvitationBreadcrumbLine(longSubj, 42, "check receipt")
	if n := utf8.RuneCountInString(line); n > BreadcrumbLineMax {
		t.Fatalf("long subject rune len = %d > %d: %q", n, BreadcrumbLineMax, line)
	}
	if !strings.Contains(line, `(thread #42) — reason: check receipt`) {
		t.Fatalf("lost thread ref or reason: %q", line)
	}
	longReason := strings.Repeat("r", 200)
	line2 := InvitationBreadcrumbLine("Dev #2374", 42, longReason)
	if n := utf8.RuneCountInString(line2); n > BreadcrumbLineMax {
		t.Fatalf("long reason rune len = %d > %d: %q", n, BreadcrumbLineMax, line2)
	}
	if !strings.Contains(line2, `"Dev #2374" (thread #42) — reason: `) {
		t.Fatalf("lost subject or reason prefix: %q", line2)
	}
}

func TestEntryReceiptRules(t *testing.T) {
	t.Parallel()
	if !ShouldAdvanceEntryReceipt(10, true, false) {
		t.Fatal("newly added or returning session should advance entry receipt")
	}
	for _, tc := range []struct {
		name               string
		sessionID          int64
		added              bool
		alreadyParticipant bool
	}{
		{"non-session", 0, true, false},
		{"already present session row", 10, false, true},
		{"already present without flag", 10, false, false},
		{"agent-level row already present", 10, true, true},
	} {
		if ShouldAdvanceEntryReceipt(tc.sessionID, tc.added, tc.alreadyParticipant) {
			t.Errorf("%s: ShouldAdvanceEntryReceipt = true, want false", tc.name)
		}
	}
	if got := AdvanceReceiptUpto(100, 150); got != 150 {
		t.Fatalf("AdvanceReceiptUpto(100, 150) = %d, want 150", got)
	}
	if got := AdvanceReceiptUpto(150, 100); got != 150 {
		t.Fatalf("AdvanceReceiptUpto(150, 100) = %d, want 150 (never backwards)", got)
	}
}
