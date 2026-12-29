package postgres

import (
	"bytes"
	"strings"
	"testing"

	"odea/server/internal/domain"
)

func testContentKeyRing(t *testing.T, activeID string, activeByte byte, former map[string]byte) domain.SecretKeyRing {
	t.Helper()
	ring, err := domain.NewSecretKeyRing(activeID, bytes.Repeat([]byte{activeByte}, domain.SecretKeySizeBytes))
	if err != nil {
		t.Fatalf("NewSecretKeyRing: %v", err)
	}
	for id, b := range former {
		if err := ring.AddKey(id, bytes.Repeat([]byte{b}, domain.SecretKeySizeBytes), false); err != nil {
			t.Fatalf("AddKey(%s): %v", id, err)
		}
	}
	return ring
}

func TestContentCryptoRoundTripAndRefusals(t *testing.T) {
	t.Parallel()

	ringV1 := testContentKeyRing(t, "v1", 0x11, nil)
	ringV2 := testContentKeyRing(t, "v2", 0x22, map[string]byte{"v1": 0x11})
	wrongRing := testContentKeyRing(t, "v9", 0x99, nil)

	off := contentCrypto{mode: domain.ContentEncryptionOff, ring: ringV1}
	onV1 := contentCrypto{mode: domain.ContentEncryptionOn, ring: ringV1}
	onV2 := contentCrypto{mode: domain.ContentEncryptionOn, ring: ringV2}
	wrong := contentCrypto{mode: domain.ContentEncryptionOn, ring: wrongRing}

	const plain = "# Architecture\n\nSecret sentinel phrase 42."
	storedOff, keyOff, err := off.sealText("documents", "content", 7, plain)
	if err != nil || keyOff != nil || storedOff != plain {
		t.Fatalf("off sealText = (%q, %v, %v), want plain with nil key", storedOff, keyOff, err)
	}
	openedOff, err := onV1.openText("documents", "content", 7, nil, storedOff)
	if err != nil || openedOff != plain {
		t.Fatalf("openText plain = (%q, %v), want %q", openedOff, err, plain)
	}

	storedOn, keyOn, err := onV1.sealText("documents", "content", 7, plain)
	if err != nil || keyOn == nil || *keyOn != "v1" {
		t.Fatalf("onV1 sealText = (%q, %v, %v)", storedOn, keyOn, err)
	}
	if strings.Contains(storedOn, "sentinel") {
		t.Fatalf("sealed content leaked plaintext: %q", storedOn)
	}
	openedV2, err := onV2.openText("documents", "content", 7, keyOn, storedOn)
	if err != nil || openedV2 != plain {
		t.Fatalf("onV2 openText(v1) = (%q, %v), want %q", openedV2, err, plain)
	}
	if _, err := wrong.openText("documents", "content", 7, keyOn, storedOn); err == nil {
		t.Fatal("openText with wrong key must fail")
	}
	if _, err := onV1.openText("documents", "content", 8, keyOn, storedOn); err == nil {
		t.Fatal("openText with wrong thread scope must fail")
	}
	if _, err := onV1.openText("blocks", "content", 7, keyOn, storedOn); err == nil {
		t.Fatal("openText with wrong table scope must fail")
	}
}

func TestContentCryptoOptionalJSONAndHelpers(t *testing.T) {
	t.Parallel()

	ring := testContentKeyRing(t, "v1", 0x33, nil)
	cryptoCfg := contentCrypto{mode: domain.ContentEncryptionOn, ring: ring}

	for _, nilLike := range [][]byte{nil, {}, []byte("   "), []byte("null")} {
		got, keyID, err := cryptoCfg.sealOptJSON("blocks", "choices", 10, nilLike)
		if err != nil || got != nil || keyID != nil {
			t.Fatalf("sealOptJSON(%q) = (%q, %v, %v), want (nil, nil, nil)", string(nilLike), string(got), keyID, err)
		}
	}

	emptyArr := []byte("[]")
	sealedArr, keyArr, err := cryptoCfg.sealOptJSON("blocks", "choices", 10, emptyArr)
	if err != nil || keyArr == nil || *keyArr != "v1" || bytes.Equal(sealedArr, emptyArr) {
		t.Fatalf("sealOptJSON([]) = (%s, %v, %v), want encrypted JSON string", string(sealedArr), keyArr, err)
	}
	openedArr, err := cryptoCfg.openOptJSON("blocks", "choices", 10, keyArr, sealedArr)
	if err != nil || !bytes.Equal(openedArr, emptyArr) {
		t.Fatalf("openOptJSON([]) = (%s, %v), want []", string(openedArr), err)
	}

	docPlain := "doc body"
	blkPlain := "block body"
	docSealed, docKey, err := cryptoCfg.sealText("documents", "content", 12, docPlain)
	if err != nil {
		t.Fatalf("sealText doc: %v", err)
	}
	blkSealed, blkKey, err := cryptoCfg.sealText("blocks", "content", 12, blkPlain)
	if err != nil {
		t.Fatalf("sealText block: %v", err)
	}
	tid := int64(12)
	gotFromBlock, err := cryptoCfg.decryptDocumentBody(12, docSealed, docKey, &blkSealed, &tid, blkKey)
	if err != nil || gotFromBlock != blkPlain {
		t.Fatalf("decryptDocumentBody(block) = (%q, %v), want %q", gotFromBlock, err, blkPlain)
	}
	gotFromDoc, err := cryptoCfg.decryptDocumentBody(12, docSealed, docKey, nil, nil, nil)
	if err != nil || gotFromDoc != docPlain {
		t.Fatalf("decryptDocumentBody(doc) = (%q, %v), want %q", gotFromDoc, err, docPlain)
	}
	if _, err := cryptoCfg.decryptDocumentBody(12, docSealed, docKey, &docSealed, &tid, docKey); err == nil {
		t.Fatal("decryptDocumentBody must reject document ciphertext passed as block content")
	}

	if k := firstKeyID(nil, nil); k != nil {
		t.Fatalf("firstKeyID(nil, nil) = %v, want nil", k)
	}
	if k := firstKeyID(nil, keyArr, docKey); k == nil || *k != "v1" {
		t.Fatalf("firstKeyID = %v, want v1", k)
	}
}
