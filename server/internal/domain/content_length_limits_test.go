package domain

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPresetAndPinLengthValidators(t *testing.T) {
	t.Parallel()

	if got, ref := ValidatePresetTitle("  Daily Check  "); ref != nil || got != "Daily Check" {
		t.Fatalf("ValidatePresetTitle valid = (%q, %v)", got, ref)
	}
	for _, bad := range []string{"", "   ", "line1\nline2", strings.Repeat("é", PresetTitleMaxLen+1)} {
		if _, ref := ValidatePresetTitle(bad); ref == nil {
			t.Errorf("ValidatePresetTitle(%q) should fail", bad)
		}
	}
	if _, ref := ValidatePresetContent("   "); ref == nil {
		t.Error("ValidatePresetContent empty should fail")
	}

	note120 := strings.Repeat("é", ThreadPinNoteMaxLen)
	if got, ref := ValidateThreadPinNote("waiting", &note120); ref != nil || got == nil || *got != note120 {
		t.Fatalf("ValidateThreadPinNote 120 runes = (%v, %v)", got, ref)
	}
	note121 := strings.Repeat("é", ThreadPinNoteMaxLen+1)
	if _, ref := ValidateThreadPinNote("waiting", &note121); ref == nil {
		t.Error("ValidateThreadPinNote >120 runes should fail")
	}
	if _, ref := ValidateThreadPinNote("pin", &note120); ref == nil {
		t.Error("ValidateThreadPinNote on non-waiting kind should fail")
	}
}

func TestThreadEntryAndDecisionLengthValidators(t *testing.T) {
	t.Parallel()

	if got, ref := ValidateJoinRequestReason("  Review PR  "); ref != nil || got != "Review PR" {
		t.Fatalf("ValidateJoinRequestReason = (%q, %v)", got, ref)
	}
	if _, ref := ValidateJoinRequestReason(strings.Repeat("a", JoinRequestReasonMaxLen+1)); ref == nil {
		t.Error("ValidateJoinRequestReason >200 should fail")
	}
	if got := NormalizeEntryRequestDecisionNote("   "); got != nil {
		t.Errorf("NormalizeEntryRequestDecisionNote blank = %v, want nil", got)
	}
	if got := NormalizeEntryRequestDecisionNote(strings.Repeat("é", EntryRequestDecisionNoteMax+50)); got == nil || utf8.RuneCountInString(*got) != EntryRequestDecisionNoteMax {
		t.Errorf("NormalizeEntryRequestDecisionNote len = %v", got)
	}
	operator := Actor{Kind: ActorOperator, UserID: 1}
	session := Actor{Kind: ActorSession, UserID: 1, SessionID: 2}
	maxHumanNote := strings.Repeat("é", OperatorEntryRequestDecisionNoteMax)
	if reason, note, refusal := PrepareEntryRequestRejectionReason(operator, " "+maxHumanNote+" "); refusal != nil || reason != maxHumanNote || note == nil || *note != maxHumanNote {
		t.Fatalf("PrepareEntryRequestRejectionReason operator 4000 = (%d, %v, %v)", utf8.RuneCountInString(reason), note != nil, refusal)
	}
	if _, _, refusal := PrepareEntryRequestRejectionReason(operator, strings.Repeat("é", OperatorEntryRequestDecisionNoteMax+1)); refusal == nil {
		t.Error("PrepareEntryRequestRejectionReason operator >4000 should fail")
	}
	if _, note, refusal := PrepareEntryRequestRejectionReason(session, strings.Repeat("é", EntryRequestDecisionNoteMax+50)); refusal != nil || note == nil || utf8.RuneCountInString(*note) != EntryRequestDecisionNoteMax {
		t.Fatalf("PrepareEntryRequestRejectionReason session = (%v, %v)", note, refusal)
	}

	if _, ref := ValidateMandateLine("line1\nline2"); ref == nil {
		t.Error("ValidateMandateLine multiline should fail")
	}
	if _, ref := ValidateMandateLine(strings.Repeat("é", MandateLineMaxLen+1)); ref == nil {
		t.Error("ValidateMandateLine >200 should fail")
	}

	if _, ref := ValidateDecisionText(strings.Repeat("é", DecisionTextMaxLen+1)); ref == nil {
		t.Error("ValidateDecisionText >500 should fail")
	}
	if got, ref := ValidateDecisionText("  Ship it  "); ref != nil || got != "Ship it" {
		t.Fatalf("ValidateDecisionText = (%q, %v)", got, ref)
	}
}

func TestContentBlockAndMiscLengthValidators(t *testing.T) {
	t.Parallel()

	if got, ref := ValidateBlockCaption("  "); ref != nil || got != nil {
		t.Errorf("ValidateBlockCaption blank = (%v, %v)", got, ref)
	}
	if _, ref := ValidateBlockCaption(strings.Repeat("é", BlockCaptionMaxLen+1)); ref == nil {
		t.Error("ValidateBlockCaption >500 should fail")
	}

	tooLong501 := strings.Repeat("é", ProposalReasonMax+1)
	if _, ref := ValidateProposalReason(&tooLong501); ref == nil {
		t.Error("ValidateProposalReason >500 should fail")
	}
	if _, ref := ValidateProposalDecisionReason(&tooLong501); ref == nil {
		t.Error("ValidateProposalDecisionReason >500 should fail")
	}

	if _, ref := ValidateSecretNote(strings.Repeat("é", SecretNoteMaxLen+1)); ref == nil {
		t.Error("ValidateSecretNote >200 should fail")
	}
	if got := NormalizeServedWelcomeBody(strings.Repeat("é", ServedWelcomeBodyMaxLen+10)); utf8.RuneCountInString(got) != ServedWelcomeBodyMaxLen {
		t.Errorf("NormalizeServedWelcomeBody rune count = %d", utf8.RuneCountInString(got))
	}
	if got := NormalizePermissionReason("  " + strings.Repeat("é", PermissionReasonMaxLen+10) + "  "); utf8.RuneCountInString(got) != PermissionReasonMaxLen {
		t.Errorf("NormalizePermissionReason rune count = %d", utf8.RuneCountInString(got))
	}
}
