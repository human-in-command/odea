package postgres

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/server/internal/domain"
)

func TestOrchestrationCryptoActionsAndHandoffs(t *testing.T) {
	t.Parallel()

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

	const ownerID int64 = 99
	var off, onV1, onV2, wrong contentCrypto
	off.configure(domain.ContentEncryptionOff, ringV1)
	onV1.configure(domain.ContentEncryptionOn, ringV1)
	onV2.configure(domain.ContentEncryptionOn, ringV2)
	wrong.configure(domain.ContentEncryptionOn, wrongRing)

	plainActionParams := []byte(`{"role":"dev","tool":"codex","brief":"TopSecretLaunchBriefMarker99","level_fallback":{"from":"high","to":"mid"}}`)
	plainActionResult := []byte(`{"session_id":7,"session_key":"sk-clear","error":"TopSecretLaunchErrorMarker99"}`)

	offAct, err := off.sealActionFields(ownerID, nil, plainActionParams, plainActionResult)
	if err != nil {
		t.Fatalf("off sealActionFields: %v", err)
	}
	if offAct.keyID != nil {
		t.Fatalf("off mode set keyID=%v", *offAct.keyID)
	}
	if string(offAct.parameters) != string(plainActionParams) || string(offAct.result) != string(plainActionResult) {
		t.Fatalf("off mode altered action JSON")
	}

	v1Act, err := onV1.sealActionFields(ownerID, nil, plainActionParams, plainActionResult)
	if err != nil {
		t.Fatalf("v1 sealActionFields: %v", err)
	}
	if v1Act.keyID == nil || *v1Act.keyID != "v1" {
		t.Fatalf("v1 keyID = %v, want v1", v1Act.keyID)
	}
	if strings.Contains(string(v1Act.parameters), "TopSecretLaunchBriefMarker99") || strings.Contains(string(v1Act.parameters), "level_fallback") {
		t.Fatalf("actions.parameters leaked sensitive content: %s", string(v1Act.parameters))
	}
	if strings.Contains(string(v1Act.result), "TopSecretLaunchErrorMarker99") {
		t.Fatalf("actions.result leaked sensitive content: %s", string(v1Act.result))
	}
	var envParams, envResult map[string]json.RawMessage
	if err := json.Unmarshal(v1Act.parameters, &envParams); err != nil {
		t.Fatalf("unmarshal sealed params: %v", err)
	}
	if string(envParams["role"]) != `"dev"` || string(envParams["tool"]) != `"codex"` || len(envParams["_sealed"]) == 0 {
		t.Fatalf("clear keys or _sealed missing in sealed params: %s", string(v1Act.parameters))
	}
	if err := json.Unmarshal(v1Act.result, &envResult); err != nil {
		t.Fatalf("unmarshal sealed result: %v", err)
	}
	if string(envResult["session_id"]) != "7" || string(envResult["session_key"]) != `"sk-clear"` || len(envResult["_sealed"]) == 0 {
		t.Fatalf("clear keys or _sealed missing in sealed result: %s", string(v1Act.result))
	}

	gotParams, err := onV2.openActionJSON(ownerID, "parameters", v1Act.keyID, v1Act.parameters)
	if err != nil {
		t.Fatalf("v2 openActionJSON(parameters): %v", err)
	}
	gotResult, err := onV2.openActionJSON(ownerID, "result", v1Act.keyID, v1Act.result)
	if err != nil {
		t.Fatalf("v2 openActionJSON(result): %v", err)
	}
	if !strings.Contains(string(gotParams), "TopSecretLaunchBriefMarker99") || !strings.Contains(string(gotParams), `"level_fallback"`) {
		t.Fatalf("decrypted params missing fields: %s", string(gotParams))
	}
	if !strings.Contains(string(gotResult), "TopSecretLaunchErrorMarker99") {
		t.Fatalf("decrypted result missing error: %s", string(gotResult))
	}

	if _, err := onV2.openActionJSON(ownerID+1, "parameters", v1Act.keyID, v1Act.parameters); err == nil {
		t.Fatal("expected AAD mismatch on wrong ownerID")
	}
	if _, err := wrong.openActionJSON(ownerID, "parameters", v1Act.keyID, v1Act.parameters); err == nil {
		t.Fatal("expected decryption failure on wrong key ring")
	}

	v2Partial, err := onV2.sealActionFields(ownerID, v1Act.keyID, gotParams, []byte(`{"session_id":7,"message":"UpdatedMessageMarker99"}`))
	if err != nil {
		t.Fatalf("v2 partial reseal: %v", err)
	}
	if v2Partial.keyID == nil || *v2Partial.keyID != "v2" {
		t.Fatalf("resealed keyID = %v, want v2", v2Partial.keyID)
	}
	reopenedParams, err := onV2.openActionJSON(ownerID, "parameters", v2Partial.keyID, v2Partial.parameters)
	if err != nil || !strings.Contains(string(reopenedParams), "TopSecretLaunchBriefMarker99") {
		t.Fatalf("reopened params after rotation = (%s, %v)", string(reopenedParams), err)
	}

	offReseal, err := off.sealActionFields(ownerID, v1Act.keyID, gotParams, gotResult)
	if err != nil {
		t.Fatalf("off reseal of encrypted row: %v", err)
	}
	if offReseal.keyID == nil {
		t.Fatal("updating an already-encrypted row in off mode must keep encryption")
	}

	note := "TopSecretHandoffNoteMarker99"
	reason := "TopSecretHandoffReasonMarker99"
	hParams := []byte(`{"role":"reviewer","model":"gpt-5","brief":"TopSecretHandoffBriefMarker99"}`)
	v1Handoff, err := onV1.sealHandoffFields(ownerID, nil, &note, &reason, hParams)
	if err != nil {
		t.Fatalf("v1 sealHandoffFields: %v", err)
	}
	if v1Handoff.keyID == nil || *v1Handoff.keyID != "v1" {
		t.Fatalf("handoff keyID = %v, want v1", v1Handoff.keyID)
	}
	if strings.Contains(derefText(v1Handoff.handoffNote), "Marker99") ||
		strings.Contains(derefText(v1Handoff.reason), "Marker99") ||
		strings.Contains(string(v1Handoff.parameters), "Marker99") {
		t.Fatalf("handoff sealed columns leaked plaintext")
	}
	openNote, err := onV2.openHandoffOptText(ownerID, "handoff_note", v1Handoff.keyID, v1Handoff.handoffNote)
	if err != nil || derefText(openNote) != note {
		t.Fatalf("open handoff_note = (%v, %v)", openNote, err)
	}
	openReason, err := onV2.openHandoffOptText(ownerID, "reason", v1Handoff.keyID, v1Handoff.reason)
	if err != nil || derefText(openReason) != reason {
		t.Fatalf("open reason = (%v, %v)", openReason, err)
	}
	openHParams, err := onV2.openHandoffJSON(ownerID, v1Handoff.keyID, v1Handoff.parameters)
	if err != nil || !strings.Contains(string(openHParams), "TopSecretHandoffBriefMarker99") {
		t.Fatalf("open handoff parameters = (%s, %v)", string(openHParams), err)
	}
	if _, err := onV2.openHandoffOptText(ownerID+1, "handoff_note", v1Handoff.keyID, v1Handoff.handoffNote); err == nil {
		t.Fatal("expected AAD mismatch on wrong handoff ownerID")
	}

	merged, err := mergeJSONObject([]byte(`{"a":1,"b":"old"}`), []byte(`{"b":"new","c":true}`))
	if err != nil {
		t.Fatalf("mergeJSONObject: %v", err)
	}
	if !strings.Contains(string(merged), `"b":"new"`) || !strings.Contains(string(merged), `"c":true`) || !strings.Contains(string(merged), `"a":1`) {
		t.Fatalf("unexpected merged json: %s", string(merged))
	}
	deleted, err := deleteJSONObjectKey(merged, "b")
	if err != nil {
		t.Fatalf("deleteJSONObjectKey: %v", err)
	}
	if strings.Contains(string(deleted), `"b"`) || !strings.Contains(string(deleted), `"a":1`) {
		t.Fatalf("unexpected deleted json: %s", string(deleted))
	}
}
