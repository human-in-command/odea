package postgres

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"odea/server/internal/domain"
)

func testMessageCryptoRing(t *testing.T, activeID string, activeByte byte, former map[string]byte) domain.SecretKeyRing {
	t.Helper()
	ring, err := domain.NewSecretKeyRing(activeID, bytes.Repeat([]byte{activeByte}, domain.SecretKeySizeBytes))
	if err != nil {
		t.Fatalf("NewSecretKeyRing: %v", err)
	}
	for id, b := range former {
		if err := ring.AddKey(id, bytes.Repeat([]byte{b}, domain.SecretKeySizeBytes), false); err != nil {
			t.Fatalf("AddKey %s: %v", id, err)
		}
	}
	return ring
}

func TestMessageCryptoSealAndOpenAllEightColumns(t *testing.T) {
	t.Parallel()

	ring := testMessageCryptoRing(t, "v1", 0x31, nil)
	enc := contentCrypto{mode: domain.ContentEncryptionOn, ring: ring}
	ownerID := int64(7)
	summary := "Confidential summary"
	answerText := "Approved option one"
	withdrawn := "Duplicate request"
	optionsJSON := []byte(`["Deploy canary","Hold release"]`)
	evidenceJSON := []byte(`[{"quote":"latency dropped"}]`)
	eventDataJSON := []byte(`{"action":"ready","document_id":12,"title":"Secret architecture doc"}`)
	answerOptionsJSON := []byte(`[0]`)

	sealed, err := enc.sealMessageFields(messageContentInput{
		threadID:        42,
		ownerUserID:     &ownerID,
		kind:            domain.MessageKindRequest,
		content:         "Should we ship canary?",
		summary:         &summary,
		options:         optionsJSON,
		evidence:        evidenceJSON,
		eventData:       eventDataJSON,
		answerText:      &answerText,
		answerOptions:   answerOptionsJSON,
		withdrawnReason: &withdrawn,
	})
	if err != nil {
		t.Fatalf("sealMessageFields: %v", err)
	}
	if sealed.contentKeyID == nil || *sealed.contentKeyID != "v1" {
		t.Fatalf("contentKeyID = %v, want v1", sealed.contentKeyID)
	}
	for col, raw := range map[string]string{
		"content":          sealed.content,
		"summary":          derefText(sealed.summary),
		"options":          string(sealed.options),
		"evidence":         string(sealed.evidence),
		"event_data":       string(sealed.eventData),
		"answer_text":      derefText(sealed.answerText),
		"withdrawn_reason": derefText(sealed.withdrawnReason),
	} {
		for _, needle := range []string{"canary", "Confidential", "Hold release", "latency", "Secret architecture", "Approved", "Duplicate"} {
			if strings.Contains(raw, needle) {
				t.Fatalf("sealed %s leaked %q: %s", col, needle, raw)
			}
		}
	}

	var env map[string]json.RawMessage
	if err := json.Unmarshal(sealed.eventData, &env); err != nil {
		t.Fatalf("unmarshal sealed event_data: %v", err)
	}
	if _, ok := env["action"]; !ok {
		t.Fatalf("clear key action missing from sealed event_data: %s", sealed.eventData)
	}
	if _, ok := env["document_id"]; !ok {
		t.Fatalf("clear key document_id missing from sealed event_data: %s", sealed.eventData)
	}
	if _, ok := env["title"]; ok {
		t.Fatalf("non-clear key title exposed in sealed event_data: %s", sealed.eventData)
	}

	if len(sealed.searchMarks) == 0 {
		t.Fatal("expected non-empty searchMarks")
	}
	query, ref := domain.BuildMemorySearchQuery(domain.MemorySearchInput{Text: "approved"})
	if ref != nil {
		t.Fatalf("BuildMemorySearchQuery: %v", ref)
	}
	wantMarks, err := domain.QuerySearchMarks(ring, "v1", domain.OwnerSearchMarkScope(ownerID), query.Terms)
	if err != nil {
		t.Fatalf("QuerySearchMarks: %v", err)
	}
	for _, wantMark := range wantMarks {
		found := false
		for _, storedMark := range sealed.searchMarks {
			if storedMark == wantMark {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected search mark %d for 'approved' in %v", wantMark, sealed.searchMarks)
		}
	}

	opened, err := enc.openStoredMessageContentRow(storedMessageContentRow{
		threadID:        42,
		ownerUserID:     &ownerID,
		kind:            domain.MessageKindRequest,
		contentKeyID:    sealed.contentKeyID,
		content:         sealed.content,
		summary:         sealed.summary,
		options:         sealed.options,
		evidence:        sealed.evidence,
		eventData:       sealed.eventData,
		answerText:      sealed.answerText,
		answerOptions:   answerOptionsJSON,
		withdrawnReason: sealed.withdrawnReason,
	})
	if err != nil {
		t.Fatalf("openStoredMessageContentRow: %v", err)
	}
	if opened.content != "Should we ship canary?" || derefText(opened.summary) != summary ||
		derefText(opened.answerText) != answerText || derefText(opened.withdrawnReason) != withdrawn {
		t.Fatalf("opened text mismatch: %+v", opened)
	}
	if !bytes.Equal(opened.options, optionsJSON) || !bytes.Equal(opened.evidence, evidenceJSON) {
		t.Fatalf("opened json mismatch: options=%s evidence=%s", opened.options, opened.evidence)
	}
	if !hasJSONObjectKey(opened.eventData, "title") || !hasJSONObjectKey(opened.eventData, "document_id") {
		t.Fatalf("opened event_data missing expected keys: %s", opened.eventData)
	}

	wrongEnc := contentCrypto{mode: domain.ContentEncryptionOn, ring: testMessageCryptoRing(t, "v9", 0x99, nil)}
	if _, err := wrongEnc.openMessageText(42, "content", sealed.contentKeyID, sealed.content); err == nil {
		t.Fatal("expected decryption error with wrong key ring")
	}
	if _, err := wrongEnc.openMessageEventData(42, sealed.contentKeyID, sealed.eventData); err == nil {
		t.Fatal("expected event_data decryption error with wrong key ring")
	}
}

func TestMessageCryptoEraseAndOffMode(t *testing.T) {
	t.Parallel()

	ring := testMessageCryptoRing(t, "v1", 0x44, nil)
	enc := contentCrypto{mode: domain.ContentEncryptionOn, ring: ring}
	sealedBody, reason, keyID, err := enc.sealErasedMessage(15, "PII removed")
	if err != nil {
		t.Fatalf("sealErasedMessage: %v", err)
	}
	if keyID == nil || *keyID != "v1" || strings.Contains(reason, "PII removed") {
		t.Fatalf("expected encrypted erase reason, got key=%v reason=%q", keyID, reason)
	}
	gotC, err := enc.openMessageText(15, "content", keyID, sealedBody)
	if err != nil || gotC != "" {
		t.Fatalf("open erased content = (%q, %v), want empty", gotC, err)
	}
	gotReason, err := enc.openMessageText(15, "deleted_reason", keyID, reason)
	if err != nil || gotReason != "PII removed" {
		t.Fatalf("open erased reason = (%q, %v), want 'PII removed'", gotReason, err)
	}

	off := contentCrypto{mode: domain.ContentEncryptionOff, ring: ring}
	cOff, rOff, kOff, err := off.sealErasedMessage(15, "plain erase")
	if err != nil || cOff != "" || rOff != "plain erase" || kOff != nil {
		t.Fatalf("off sealErasedMessage = (%q, %q, %v, %v)", cOff, rOff, kOff, err)
	}
}
