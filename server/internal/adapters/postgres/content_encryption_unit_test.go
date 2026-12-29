package postgres

import (
	"strings"
	"testing"

	"odea/server/internal/domain"
)

func TestContentCryptoSealAndReadThreadFields(t *testing.T) {
	t.Parallel()

	keyV1 := strings.Repeat("a1", 32)
	keyV2 := strings.Repeat("b2", 32)
	ringV1, err := domain.NewSecretKeyRingFromHex("v1", keyV1)
	if err != nil {
		t.Fatalf("ringV1: %v", err)
	}
	ringV2, err := domain.NewSecretKeyRingFromHex("v2", keyV2)
	if err != nil {
		t.Fatalf("ringV2: %v", err)
	}
	if err := ringV2.AddFormerKeys("v1:" + keyV1); err != nil {
		t.Fatalf("AddFormerKeys: %v", err)
	}

	ownerID := int64(42)
	threadID := int64(77)

	var off contentCrypto
	off.configure(domain.ContentEncryptionOff, ringV1)
	plainGoal := "Ship clean encryption"
	plainSealed, err := off.sealThreadFields(threadID, &ownerID, nil, "Plain subject", &plainGoal, nil, nil)
	if err != nil {
		t.Fatalf("off sealThreadFields: %v", err)
	}
	if plainSealed.keyID != nil || plainSealed.searchMarks != nil {
		t.Fatalf("off mode must not set keyID/searchMarks: %+v", plainSealed)
	}
	if plainSealed.subject != "Plain subject" || derefText(plainSealed.goal) != plainGoal {
		t.Fatalf("off mode altered plaintext: %+v", plainSealed)
	}

	var onV1 contentCrypto
	onV1.configure(domain.ContentEncryptionOn, ringV1)
	goal := "UniqueGoalMarker42"
	conc := "UniqueConclusionMarker42"
	quote := "UniqueQuoteMarker42"
	sealed, err := onV1.sealThreadFields(threadID, &ownerID, nil, "UniqueSubjectMarker42", &goal, &conc, &quote)
	if err != nil {
		t.Fatalf("on sealThreadFields: %v", err)
	}
	if sealed.keyID == nil || *sealed.keyID != "v1" {
		t.Fatalf("keyID = %v, want v1", sealed.keyID)
	}
	if len(sealed.searchMarks) == 0 {
		t.Fatal("expected non-empty search marks")
	}
	for label, val := range map[string]string{
		"subject":     sealed.subject,
		"goal":        derefText(sealed.goal),
		"conclusion":  derefText(sealed.conclusion),
		"human_quote": derefText(sealed.humanQuote),
	} {
		if strings.Contains(val, "Marker42") {
			t.Fatalf("%s ciphertext leaked plaintext marker: %q", label, val)
		}
	}

	var onV2 contentCrypto
	onV2.configure(domain.ContentEncryptionOn, ringV2)
	gotSubj, err := onV2.readThreadText(threadID, "subject", sealed.keyID, sealed.subject)
	if err != nil || gotSubj != "UniqueSubjectMarker42" {
		t.Fatalf("readThreadText(subject) = (%q, %v)", gotSubj, err)
	}
	gotGoal, err := onV2.readOptionalThreadText(threadID, "goal", sealed.keyID, sealed.goal)
	if err != nil || gotGoal != goal {
		t.Fatalf("readOptionalThreadText(goal) = (%q, %v)", gotGoal, err)
	}
	gotConc, err := onV2.readOptionalThreadText(threadID, "conclusion", sealed.keyID, sealed.conclusion)
	if err != nil || gotConc != conc {
		t.Fatalf("readOptionalThreadText(conclusion) = (%q, %v)", gotConc, err)
	}
	gotQuote, err := onV2.readOptionalThreadText(threadID, "human_quote", sealed.keyID, sealed.humanQuote)
	if err != nil || gotQuote != quote {
		t.Fatalf("readOptionalThreadText(human_quote) = (%q, %v)", gotQuote, err)
	}

	if _, err := onV2.readThreadText(threadID+1, "subject", sealed.keyID, sealed.subject); err == nil {
		t.Fatal("expected AAD mismatch error for wrong threadID")
	}

	empty := ""
	minimal, err := onV1.sealThreadFields(threadID, &ownerID, nil, "Only subject", &empty, nil, &empty)
	if err != nil {
		t.Fatalf("minimal sealThreadFields: %v", err)
	}
	if minimal.goal != nil || minimal.conclusion != nil || minimal.humanQuote != nil {
		t.Fatalf("empty optional fields must stay nil: %+v", minimal)
	}
}

func TestContentCryptoSealAndReadSatelliteFields(t *testing.T) {
	t.Parallel()

	keyV1 := strings.Repeat("e5", 32)
	keyV2 := strings.Repeat("f6", 32)
	wrongKey := strings.Repeat("19", 32)
	ringV1, err := domain.NewSecretKeyRingFromHex("v1", keyV1)
	if err != nil {
		t.Fatalf("ringV1: %v", err)
	}
	ringV2, err := domain.NewSecretKeyRingFromHex("v2", keyV2)
	if err != nil {
		t.Fatalf("ringV2: %v", err)
	}
	if err := ringV2.AddFormerKeys("v1:" + keyV1); err != nil {
		t.Fatalf("AddFormerKeys: %v", err)
	}
	wrongRing, err := domain.NewSecretKeyRingFromHex("v3", wrongKey)
	if err != nil {
		t.Fatalf("wrongRing: %v", err)
	}

	var (
		off   contentCrypto
		onV1  contentCrypto
		onV2  contentCrypto
		wrong contentCrypto
	)
	off.configure(domain.ContentEncryptionOff, ringV1)
	onV1.configure(domain.ContentEncryptionOn, ringV1)
	onV2.configure(domain.ContentEncryptionOn, ringV2)
	wrong.configure(domain.ContentEncryptionOn, wrongRing)

	ownerID := int64(55)
	threadID := int64(88)

	sealedDec, err := onV1.sealDecisionFields(threadID, &ownerID, nil, "CobaltDecisionMarker")
	if err != nil {
		t.Fatalf("sealDecisionFields: %v", err)
	}
	if sealedDec.keyID == nil || *sealedDec.keyID != "v1" || len(sealedDec.searchMarks) == 0 {
		t.Fatalf("unexpected sealed decision: %+v", sealedDec)
	}
	if strings.Contains(sealedDec.text, "CobaltDecisionMarker") {
		t.Fatalf("decision ciphertext leaked plaintext: %q", sealedDec.text)
	}
	gotDec, err := onV2.readContentText(domain.ThreadContentScope("decisions", "text", threadID), sealedDec.keyID, sealedDec.text)
	if err != nil || gotDec != "CobaltDecisionMarker" {
		t.Fatalf("read decision = (%q, %v)", gotDec, err)
	}
	if _, err := wrong.readContentText(domain.ThreadContentScope("decisions", "text", threadID), sealedDec.keyID, sealedDec.text); err == nil {
		t.Fatal("expected error with wrong key on decision")
	}

	resText := "DoneResultMarker"
	ansText := "HumanAnswerMarker"
	sealedRS, err := onV1.sealRequestStatusFields(threadID, &resText, &ansText)
	if err != nil {
		t.Fatalf("sealRequestStatusFields: %v", err)
	}
	if sealedRS.keyID == nil || *sealedRS.keyID != "v1" {
		t.Fatalf("request status keyID = %v", sealedRS.keyID)
	}
	if strings.Contains(derefText(sealedRS.result), resText) || strings.Contains(derefText(sealedRS.answerText), ansText) {
		t.Fatalf("request status leaked plaintext: %+v", sealedRS)
	}
	gotRes, err := onV2.readOptionalContentText(domain.ThreadContentScope("request_statuses", "result", threadID), sealedRS.keyID, sealedRS.result)
	if err != nil || gotRes != resText {
		t.Fatalf("read result = (%q, %v)", gotRes, err)
	}
	gotAns, err := onV2.readOptionalContentText(domain.ThreadContentScope("request_statuses", "answer_text", threadID), sealedRS.keyID, sealedRS.answerText)
	if err != nil || gotAns != ansText {
		t.Fatalf("read answer_text = (%q, %v)", gotAns, err)
	}
	if _, err := wrong.readOptionalContentText(domain.ThreadContentScope("request_statuses", "answer_text", threadID), sealedRS.keyID, sealedRS.answerText); err == nil {
		t.Fatal("expected error with wrong key on request_statuses.answer_text")
	}
	emptyRes := ""
	emptySealedRS, err := onV1.sealRequestStatusFields(threadID, &emptyRes, nil)
	if err != nil || emptySealedRS.result == nil || emptySealedRS.keyID == nil {
		t.Fatalf("non-nil empty result must stay non-nil: %+v, err=%v", emptySealedRS, err)
	}

	threadScope, err := breadcrumbLineScope(&threadID, 0)
	if err != nil {
		t.Fatalf("thread breadcrumb scope: %v", err)
	}
	sealedThreadBC, threadBCKey, err := onV1.sealContentText(threadScope, "ThreadBreadcrumbMarker")
	if err != nil {
		t.Fatalf("seal thread breadcrumb: %v", err)
	}
	gotThreadBC, err := onV2.readBreadcrumbLine(&threadID, 0, threadBCKey, sealedThreadBC)
	if err != nil || gotThreadBC != "ThreadBreadcrumbMarker" {
		t.Fatalf("read thread breadcrumb = (%q, %v)", gotThreadBC, err)
	}
	if _, err := onV2.readBreadcrumbLine(nil, ownerID, threadBCKey, sealedThreadBC); err == nil {
		t.Fatal("expected AAD mismatch when reading thread breadcrumb with owner scope")
	}

	ownerScope, err := breadcrumbLineScope(nil, ownerID)
	if err != nil {
		t.Fatalf("owner breadcrumb scope: %v", err)
	}
	sealedOwnerBC, ownerBCKey, err := onV1.sealContentText(ownerScope, "OwnerBreadcrumbMarker")
	if err != nil {
		t.Fatalf("seal owner breadcrumb: %v", err)
	}
	gotOwnerBC, err := onV2.readBreadcrumbLine(nil, ownerID, ownerBCKey, sealedOwnerBC)
	if err != nil || gotOwnerBC != "OwnerBreadcrumbMarker" {
		t.Fatalf("read owner breadcrumb = (%q, %v)", gotOwnerBC, err)
	}
	if _, err := wrong.readBreadcrumbLine(nil, ownerID, ownerBCKey, sealedOwnerBC); err == nil {
		t.Fatal("expected wrong key error on owner breadcrumb")
	}

	reason := "WakeupEndReasonMarker"
	sealedWk, err := onV1.sealWakeupFields(threadID, "WakeupBodyMarker", &reason)
	if err != nil {
		t.Fatalf("sealWakeupFields: %v", err)
	}
	if strings.Contains(sealedWk.body, "WakeupBodyMarker") || strings.Contains(derefText(sealedWk.endReason), reason) {
		t.Fatalf("wakeup leaked plaintext: %+v", sealedWk)
	}
	gotBody, err := onV2.readContentText(domain.ThreadContentScope("wakeups", "body", threadID), sealedWk.keyID, sealedWk.body)
	if err != nil || gotBody != "WakeupBodyMarker" {
		t.Fatalf("read wakeup body = (%q, %v)", gotBody, err)
	}
	gotReason, err := onV2.readOptionalContentText(domain.ThreadContentScope("wakeups", "end_reason", threadID), sealedWk.keyID, sealedWk.endReason)
	if err != nil || gotReason != reason {
		t.Fatalf("read wakeup end_reason = (%q, %v)", gotReason, err)
	}

	note := "PinNoteMarker"
	sealedPin, pinKey, err := onV1.sealOptionalContentTextPtr(domain.ThreadContentScope("thread_pins", "note", threadID), &note)
	if err != nil || pinKey == nil || strings.Contains(derefText(sealedPin), note) {
		t.Fatalf("seal pin note = (%v, %v, %v)", sealedPin, pinKey, err)
	}
	gotPin, err := onV2.readOptionalContentTextPtr(domain.ThreadContentScope("thread_pins", "note", threadID), pinKey, sealedPin)
	if err != nil || derefText(gotPin) != note {
		t.Fatalf("read pin note = (%v, %v)", gotPin, err)
	}
	plainPin, plainPinKey, err := off.sealOptionalContentTextPtr(domain.ThreadContentScope("thread_pins", "note", threadID), &note)
	if err != nil || plainPinKey != nil || derefText(plainPin) != note {
		t.Fatalf("off pin note = (%v, %v, %v)", plainPin, plainPinKey, err)
	}
}
