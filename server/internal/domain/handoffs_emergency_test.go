package domain

import (
	"strings"
	"testing"
	"time"
)

const (
	emergencyHistoricalBriefHeading = "## Original brief from the initial launch (historical — may be superseded)"
	emergencyRebuildReminder        = "Rebuild current state from your threads and local files first; do not redo finished phases or work already superseded in your threads."
)

func emergencyInstruction(input HandoffInstructionInput) string {
	input.Requester = "Odea"
	input.OldSession = "dev@host#abcde"
	input.EmergencyCause = UnavailableCauseExhausted
	input.Threads = []HandoffThreadInventory{{ID: 42, Subject: "Failover"}}
	return BuildSuccessorInstruction(input)
}

func TestEmergencyLastKnownNoteWithDateReplacesOriginalBrief(t *testing.T) {
	recorded := time.Date(2026, 12, 30, 8, 25, 0, 0, time.UTC)
	got := emergencyInstruction(HandoffInstructionInput{
		OriginalRole:    "Backend engineer",
		OriginalBrief:   "Deliver the failover fix.",
		LastKnownNote:   "## In progress\nRetry queue migration, step 3.",
		LastKnownNoteAt: &recorded,
	})
	for _, want := range []string{
		"## Last known handoff note in this lineage (recorded 2026-12-30 08:25 UTC — before the cut-off)",
		"It predates the cut-off: check the messages in your threads written after 2026-12-30 08:25 UTC before acting.",
		"## In progress\nRetry queue migration, step 3.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("dated last known note missing %q\n--- full ---\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"## Original brief", "Deliver the failover fix.", emergencyHistoricalBriefHeading} {
		if strings.Contains(got, unwanted) {
			t.Errorf("dated last known note must not carry %q\n--- full ---\n%s", unwanted, got)
		}
	}
}

func TestEmergencyLastKnownNoteWithoutDateFallsBackToText(t *testing.T) {
	got := emergencyInstruction(HandoffInstructionInput{
		OriginalBrief: "Deliver the failover fix.",
		LastKnownNote: "## In progress\nRetry queue migration, step 3.",
	})
	for _, want := range []string{
		"## Last known handoff note in this lineage (from an earlier handoff — before the cut-off)",
		"It predates the cut-off: check the messages in your threads written after it before acting.",
		"## In progress\nRetry queue migration, step 3.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("undated last known note missing %q\n--- full ---\n%s", want, got)
		}
	}
	if strings.Contains(got, "recorded ") {
		t.Errorf("undated last known note must not invent a date\n--- full ---\n%s", got)
	}
	for _, unwanted := range []string{"## Original brief", "Deliver the failover fix.", emergencyRebuildReminder} {
		if strings.Contains(got, unwanted) {
			t.Errorf("undated last known note must not carry %q\n--- full ---\n%s", unwanted, got)
		}
	}
}

func TestEmergencyLastKnownNoteIsBlankIgnored(t *testing.T) {
	got := emergencyInstruction(HandoffInstructionInput{
		OriginalBrief: "Deliver the failover fix.",
		LastKnownNote: "   \n\t ",
	})
	if strings.Contains(got, "## Last known handoff note") {
		t.Errorf("a blank last known note must not render a section\n--- full ---\n%s", got)
	}
	if !strings.Contains(got, emergencyHistoricalBriefHeading) || !strings.Contains(got, "Deliver the failover fix.") {
		t.Errorf("a blank last known note must keep the historical brief\n--- full ---\n%s", got)
	}
}

func TestEmergencyWithoutLastKnownNoteFramesBriefAsHistoricalThenReminds(t *testing.T) {
	got := emergencyInstruction(HandoffInstructionInput{
		OriginalBrief: "Deliver the failover fix.",
	})
	heading := strings.Index(got, emergencyHistoricalBriefHeading)
	brief := strings.Index(got, "Deliver the failover fix.")
	reminder := strings.Index(got, emergencyRebuildReminder)
	if heading < 0 || brief < heading {
		t.Fatalf("historical brief heading must frame the brief\n--- full ---\n%s", got)
	}
	if reminder < brief {
		t.Fatalf("verification reminder must come after the original brief\n--- full ---\n%s", got)
	}
	if strings.Contains(got, "## Original brief (verbatim)") {
		t.Errorf("the imperative verbatim heading must be gone\n--- full ---\n%s", got)
	}
}

func TestEmergencyReminderIsLastWhenLaunchNoteFollowsBrief(t *testing.T) {
	got := emergencyInstruction(HandoffInstructionInput{
		OriginalBrief: "Deliver the failover fix.",
		HandoffNote:   "Note given at launch.",
	})
	launchNote := strings.Index(got, "## Note provided at launch (verbatim)")
	reminder := strings.Index(got, emergencyRebuildReminder)
	if launchNote < 0 || !strings.Contains(got, "Note given at launch.") {
		t.Fatalf("launch note must stay verbatim\n--- full ---\n%s", got)
	}
	if reminder < launchNote || reminder < strings.Index(got, "Deliver the failover fix.") {
		t.Fatalf("verification reminder must be the last instruction\n--- full ---\n%s", got)
	}
}

func TestEmergencyLastKnownNoteKeepsLaunchNote(t *testing.T) {
	got := emergencyInstruction(HandoffInstructionInput{
		LastKnownNote: "## In progress\nRetry queue migration.",
		HandoffNote:   "Note given at launch.",
	})
	if !strings.Contains(got, "## Note provided at launch (verbatim)\nNote given at launch.") {
		t.Errorf("launch note must render as before\n--- full ---\n%s", got)
	}
	if strings.Contains(got, emergencyRebuildReminder) {
		t.Errorf("a last known note needs no rebuild reminder after it\n--- full ---\n%s", got)
	}
}

func TestNormalHandoffIgnoresLastKnownNote(t *testing.T) {
	recorded := time.Date(2026, 12, 30, 8, 25, 0, 0, time.UTC)
	got := BuildSuccessorInstruction(HandoffInstructionInput{
		Requester:       "coord@host",
		OldSession:      "dev@host#abcde",
		HandoffNote:     "Next: finish.",
		LastKnownNote:   "Stale lineage note.",
		LastKnownNoteAt: &recorded,
		Threads:         []HandoffThreadInventory{{ID: 42, Subject: "Failover"}},
	})
	if strings.Contains(got, "## Last known handoff note") || strings.Contains(got, "Stale lineage note.") {
		t.Errorf("a normal handoff must not render the emergency last known note\n--- full ---\n%s", got)
	}
}
