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
