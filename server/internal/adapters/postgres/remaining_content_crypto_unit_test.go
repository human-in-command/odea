package postgres

import (
	"strings"
	"testing"

	"odea/server/internal/domain"
)

func TestRemainingContentCryptoHelpers(t *testing.T) {
	keyV1 := strings.Repeat("51", 32)
	keyV2 := strings.Repeat("62", 32)
	wrongKey := strings.Repeat("73", 32)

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

	cryptoOff := contentCrypto{mode: domain.ContentEncryptionOff, ring: ringV1}
	cryptoV1 := contentCrypto{mode: domain.ContentEncryptionOn, ring: ringV1}
	cryptoV2 := contentCrypto{mode: domain.ContentEncryptionOn, ring: ringV2}
	cryptoWrong := contentCrypto{mode: domain.ContentEncryptionOn, ring: wrongRing}

	t.Run("agent_feedback owner and thread scope fallback", func(t *testing.T) {
		plain, err := cryptoOff.sealAgentFeedbackFields(nil, 42, nil, "Title", "Detail", "Triage")
		if err != nil || plain.keyID != nil || plain.title != "Title" {
			t.Fatalf("off seal = (%+v, %v)", plain, err)
		}
		if _, err := cryptoV1.sealAgentFeedbackFields(nil, 0, nil, "Title", "Detail", ""); err == nil {
			t.Fatal("expected error when both owner and thread are missing")
		}
		tid := int64(99)
		sealed, err := cryptoV1.sealAgentFeedbackFields(nil, 0, &tid, "SecretTitle", "SecretDetail", "SecretTriage")
		if err != nil || sealed.keyID == nil || *sealed.keyID != "v1" {
			t.Fatalf("seal thread-scoped feedback = (%+v, %v)", sealed, err)
		}
		if strings.Contains(sealed.title, "SecretTitle") || strings.Contains(sealed.detail, "SecretDetail") || strings.Contains(sealed.triageNote, "SecretTriage") {
			t.Fatalf("sealed feedback leaked plaintext: %+v", sealed)
		}
		gotTitle, gotDetail, gotTriage, err := cryptoV2.openAgentFeedbackFields(0, &tid, sealed.keyID, sealed.title, sealed.detail, sealed.triageNote)
		if err != nil || gotTitle != "SecretTitle" || gotDetail != "SecretDetail" || gotTriage != "SecretTriage" {
			t.Fatalf("open feedback = (%q, %q, %q, %v)", gotTitle, gotDetail, gotTriage, err)
		}
		if _, _, _, err := cryptoWrong.openAgentFeedbackFields(0, &tid, sealed.keyID, sealed.title, sealed.detail, sealed.triageNote); err == nil {
			t.Fatal("expected wrong key to fail openAgentFeedbackFields")
		}
		kept, err := cryptoOff.sealAgentFeedbackFields(sealed.keyID, 0, &tid, gotTitle, gotDetail, "Updated")
		if err != nil || kept.keyID == nil || strings.Contains(kept.triageNote, "Updated") {
			t.Fatalf("mode=off downgraded encrypted feedback: %+v (%v)", kept, err)
		}
	})

	t.Run("entry_requests multi-column sealing and rotation", func(t *testing.T) {
		note := "RejectedNoteSecret"
		sealed, err := cryptoV1.sealEntryRequestFields(nil, 15, "JoinReasonSecret", &note)
		if err != nil || sealed.keyID == nil || *sealed.keyID != "v1" || sealed.decisionNote == nil {
			t.Fatalf("seal entry request = (%+v, %v)", sealed, err)
		}
		if strings.Contains(sealed.reason, "JoinReasonSecret") || strings.Contains(*sealed.decisionNote, "RejectedNoteSecret") {
			t.Fatalf("entry request leaked plaintext: %+v", sealed)
		}
		plainReason, err := cryptoV2.readContentText(domain.ThreadContentScope("entry_requests", "reason", 15), sealed.keyID, sealed.reason)
		if err != nil || plainReason != "JoinReasonSecret" {
			t.Fatalf("open reason = (%q, %v)", plainReason, err)
		}
		plainNote, err := cryptoV2.readOptionalContentTextPtr(domain.ThreadContentScope("entry_requests", "decision_note", 15), sealed.keyID, sealed.decisionNote)
		if err != nil || plainNote == nil || *plainNote != "RejectedNoteSecret" {
			t.Fatalf("open decision_note = (%v, %v)", plainNote, err)
		}
		rotated, err := cryptoV2.sealEntryRequestFields(sealed.keyID, 15, plainReason, plainNote)
		if err != nil || rotated.keyID == nil || *rotated.keyID != "v2" {
			t.Fatalf("rotate entry request = (%+v, %v)", rotated, err)
		}
	})

	t.Run("permission_requests jsonb array and object sealing", func(t *testing.T) {
		reason := "PermReasonSecret"
		sealed, err := cryptoV1.sealPermissionRequestFields(7, nil, []byte(`{"cmd":"SecretCmd"}`), []byte(`["allow","SecretOpt"]`), &reason)
		if err != nil || sealed.keyID == nil || *sealed.keyID != "v1" {
			t.Fatalf("seal permission request = (%+v, %v)", sealed, err)
		}
		if strings.Contains(string(sealed.input), "SecretCmd") || strings.Contains(string(sealed.options), "SecretOpt") || strings.Contains(*sealed.reason, "PermReasonSecret") {
			t.Fatalf("permission request leaked plaintext: %+v", sealed)
		}
		gotIn, err := cryptoV2.openPermissionJSON(7, "input", sealed.keyID, sealed.input)
		if err != nil || string(gotIn) != `{"cmd":"SecretCmd"}` {
			t.Fatalf("open input = (%s, %v)", gotIn, err)
		}
		gotOpts, err := cryptoV2.openPermissionJSON(7, "options", sealed.keyID, sealed.options)
		if err != nil || string(gotOpts) != `["allow","SecretOpt"]` {
			t.Fatalf("open options = (%s, %v)", gotOpts, err)
		}
		if _, err := cryptoV2.openPermissionJSON(8, "options", sealed.keyID, sealed.options); err == nil {
			t.Fatal("expected wrong owner AAD to fail openPermissionJSON")
		}
		kept, err := cryptoOff.sealPermissionRequestFields(7, sealed.keyID, nil, gotOpts, &reason)
		if err != nil || kept.keyID == nil || kept.input != nil || strings.Contains(string(kept.options), "SecretOpt") {
			t.Fatalf("mode=off downgraded encrypted permission request: %+v (%v)", kept, err)
		}
	})

	t.Run("presets and session task_contract", func(t *testing.T) {
		sealedPreset, err := cryptoV1.sealPresetFields(12, nil, "PresetTitleSecret", "PresetBodySecret")
		if err != nil || sealedPreset.keyID == nil || strings.Contains(sealedPreset.title, "PresetTitleSecret") || strings.Contains(sealedPreset.content, "PresetBodySecret") {
			t.Fatalf("seal preset = (%+v, %v)", sealedPreset, err)
		}
		keptPreset, err := cryptoOff.sealPresetFields(12, sealedPreset.keyID, "UpdatedTitle", "UpdatedBody")
		if err != nil || keptPreset.keyID == nil || strings.Contains(keptPreset.title, "UpdatedTitle") {
			t.Fatalf("mode=off downgraded encrypted preset: %+v (%v)", keptPreset, err)
		}

		sealedContract, contractKey, err := cryptoV1.sealSessionTaskContract(12, nil, []byte(`{"goal":"SecretTaskGoal"}`))
		if err != nil || contractKey == nil || strings.Contains(string(sealedContract), "SecretTaskGoal") {
			t.Fatalf("seal task_contract = (%s, %v, %v)", sealedContract, contractKey, err)
		}
		openedContract, err := cryptoV2.openSessionTaskContract(12, contractKey, sealedContract)
		if err != nil || string(openedContract) != `{"goal":"SecretTaskGoal"}` {
			t.Fatalf("open task_contract = (%s, %v)", openedContract, err)
		}
		if _, err := cryptoWrong.openSessionTaskContract(12, contractKey, sealedContract); err == nil {
			t.Fatal("expected wrong key to fail openSessionTaskContract")
		}
		keptContract, keptKey, err := cryptoOff.sealSessionTaskContract(12, contractKey, []byte(`{"goal":"NextGoal"}`))
		if err != nil || keptKey == nil || strings.Contains(string(keptContract), "NextGoal") {
			t.Fatalf("mode=off downgraded encrypted task_contract: %s (%v)", keptContract, err)
		}
	})
}
