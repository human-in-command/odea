package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestParseContentEncryptionMode(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]ContentEncryptionMode{
		"":      ContentEncryptionOff,
		"   ":   ContentEncryptionOff,
		"off":   ContentEncryptionOff,
		" OFF ": ContentEncryptionOff,
		"on":    ContentEncryptionOn,
		" ON ":  ContentEncryptionOn,
	} {
		got, err := ParseContentEncryptionMode(raw)
		if err != nil || got != want {
			t.Errorf("ParseContentEncryptionMode(%q) = (%q, %v), want (%q, nil)", raw, got, err, want)
		}
	}

	for _, bad := range []string{"true", "false", "1", "0", "maybe"} {
		_, err := ParseContentEncryptionMode(bad)
		if !errors.Is(err, ErrInvalidInput) {
			t.Errorf("ParseContentEncryptionMode(%q) error = %v, want ErrInvalidInput", bad, err)
			continue
		}
		if !strings.Contains(err.Error(), "ODEA_CONTENT_ENCRYPTION") {
			t.Errorf("ParseContentEncryptionMode(%q) error = %q, must name ODEA_CONTENT_ENCRYPTION", bad, err.Error())
		}
	}
}

func TestValidateContentEncryption(t *testing.T) {
	t.Parallel()

	if err := ValidateContentEncryption(ContentEncryptionOff, ContentKeyEphemeral); err != nil {
		t.Errorf("off + ephemeral: unexpected error %v", err)
	}
	if err := ValidateContentEncryption("", ContentKeyEphemeral); err != nil {
		t.Errorf("empty + ephemeral: unexpected error %v", err)
	}
	if err := ValidateContentEncryption(ContentEncryptionOn, ContentKeyLasting); err != nil {
		t.Errorf("on + lasting: unexpected error %v", err)
	}

	err := ValidateContentEncryption(ContentEncryptionOn, ContentKeyEphemeral)
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("on + ephemeral error = %v, want ErrInvalidInput", err)
	}
	for _, needle := range []string{"ODEA_CONTENT_ENCRYPTION", "ODEA_SECRET_KEY"} {
		if !strings.Contains(err.Error(), needle) {
			t.Errorf("error %q must mention %s", err.Error(), needle)
		}
	}
}

func TestContentStorageFormOf(t *testing.T) {
	t.Parallel()

	if got := ContentStorageFormOf(nil); got != ContentFormPlain {
		t.Errorf("nil key id = %q, want plain", got)
	}
	v1 := "v1"
	if got := ContentStorageFormOf(&v1); got != ContentFormEncrypted {
		t.Errorf("non-nil key id = %q, want encrypted", got)
	}
	empty := ""
	if got := ContentStorageFormOf(&empty); got != ContentFormEncrypted {
		t.Errorf("non-nil empty key id = %q, want encrypted", got)
	}
}

func TestSealAndOpenContentRoundTrip(t *testing.T) {
	t.Parallel()

	ring := testKeyRing(t, "v1", testKeyA, "")
	scope := ThreadContentScope("messages", "content", 42)

	for name, plain := range map[string]string{
		"empty":     "",
		"short":     "hello world",
		"multiline": "line 1\nline 2\nwith unicode: café 🚀",
		"json":      `{"brief":"deploy v2","urgent":true}`,
	} {
		t.Run(name, func(t *testing.T) {
			sealed, err := SealContent(ring, scope, plain)
			if err != nil {
				t.Fatalf("SealContent: %v", err)
			}
			if sealed.KeyID != "v1" {
				t.Fatalf("KeyID = %q, want v1", sealed.KeyID)
			}
			if plain != "" && strings.Contains(sealed.Value, plain) {
				t.Fatalf("sealed value leaks plaintext")
			}

			opened, err := OpenContent(ring, scope, sealed.KeyID, sealed.Value)
			if err != nil {
				t.Fatalf("OpenContent: %v", err)
			}
			if opened != plain {
				t.Fatalf("OpenContent = %q, want %q", opened, plain)
			}
		})
	}

	first, err := SealContent(ring, scope, "same input")
	if err != nil {
		t.Fatalf("first SealContent: %v", err)
	}
	second, err := SealContent(ring, scope, "same input")
	if err != nil {
		t.Fatalf("second SealContent: %v", err)
	}
	if first.Value == second.Value {
		t.Fatal("two seals of the same plaintext must use distinct nonces")
	}
}

func TestOpenContentRefusesContextAndKeyTampering(t *testing.T) {
	t.Parallel()

	ring := testKeyRing(t, "v2", testKeyB, "v1:"+testKeyA)
	origScope := ThreadContentScope("messages", "content", 42)
	sealed, err := SealContent(ring, origScope, "confidential brief")
	if err != nil {
		t.Fatalf("SealContent: %v", err)
	}

	cases := map[string]struct {
		ring  SecretKeyRing
		scope ContentScope
		keyID string
		value string
	}{
		"different table": {
			ring:  ring,
			scope: ThreadContentScope("documents", "content", 42),
			keyID: sealed.KeyID,
			value: sealed.Value,
		},
		"different column": {
			ring:  ring,
			scope: ThreadContentScope("messages", "summary", 42),
			keyID: sealed.KeyID,
			value: sealed.Value,
		},
		"different thread id": {
			ring:  ring,
			scope: ThreadContentScope("messages", "content", 43),
			keyID: sealed.KeyID,
			value: sealed.Value,
		},
		"different scope kind (thread vs owner)": {
			ring:  ring,
			scope: OwnerContentScope("messages", "content", 42),
			keyID: sealed.KeyID,
			value: sealed.Value,
		},
		"different key id (former key)": {
			ring:  ring,
			scope: origScope,
			keyID: "v1",
			value: sealed.Value,
		},
		"unknown key id": {
			ring:  ring,
			scope: origScope,
			keyID: "v99",
			value: sealed.Value,
		},
		"empty key id": {
			ring:  ring,
			scope: origScope,
			keyID: "",
			value: sealed.Value,
		},
		"different key under same id": {
			ring:  testKeyRing(t, "v2", testKeyA, ""),
			scope: origScope,
			keyID: sealed.KeyID,
			value: sealed.Value,
		},
		"corrupted base64": {
			ring:  ring,
			scope: origScope,
			keyID: sealed.KeyID,
			value: "not-valid-base64!!!",
		},
		"truncated ciphertext": {
			ring:  ring,
			scope: origScope,
			keyID: sealed.KeyID,
			value: "AAAA",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := OpenContent(tc.ring, tc.scope, tc.keyID, tc.value); err == nil {
				t.Fatalf("expected OpenContent to fail for %s", name)
			}
		})
	}
}

func TestContentAADRefusesInvalidScope(t *testing.T) {
	t.Parallel()

	badScopes := map[string]ContentScope{
		"empty table":        ThreadContentScope("", "content", 1),
		"colon in table":     ThreadContentScope("messages:content", "x", 1),
		"uppercase table":    ThreadContentScope("Messages", "content", 1),
		"empty column":       ThreadContentScope("messages", "", 1),
		"colon in column":    ThreadContentScope("messages", "content:thread", 1),
		"invalid scope kind": {Table: "messages", Column: "content", ScopeKind: "global", ScopeID: 1},
		"zero scope id":      ThreadContentScope("messages", "content", 0),
		"negative scope id":  OwnerContentScope("presets", "content", -5),
	}
	for name, scope := range badScopes {
		if _, err := ContentAAD(scope); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: ContentAAD error = %v, want ErrInvalidInput", name, err)
		}
	}
}

func TestStoredContentNeverGuessesFormFromText(t *testing.T) {
	t.Parallel()

	ring := testKeyRing(t, "v1", testKeyA, "")
	scope := ThreadContentScope("messages", "content", 9)

	sealed, err := SealContent(ring, scope, "looks encrypted")
	if err != nil {
		t.Fatalf("SealContent: %v", err)
	}

	gotPlain, err := ReadStoredContent(ring, scope, nil, sealed.Value)
	if err != nil {
		t.Fatalf("ReadStoredContent with nil keyID: %v", err)
	}
	if gotPlain != sealed.Value {
		t.Fatalf("nil keyID must return stored text untouched, got %q want %q", gotPlain, sealed.Value)
	}

	keyID := "v1"
	if _, err := ReadStoredContent(ring, scope, &keyID, "plain message text"); err == nil {
		t.Fatal("non-nil keyID on plain text must fail, never fall back to plain")
	}

	storedOff, keyOff, err := WriteStoredContent(ContentEncryptionOff, ring, scope, "plain text")
	if err != nil || storedOff != "plain text" || keyOff != nil {
		t.Fatalf("WriteStoredContent(off) = (%q, %v, %v)", storedOff, keyOff, err)
	}

	storedOn, keyOn, err := WriteStoredContent(ContentEncryptionOn, ring, scope, "secret text")
	if err != nil || keyOn == nil || *keyOn != "v1" || storedOn == "secret text" {
		t.Fatalf("WriteStoredContent(on) = (%q, %v, %v)", storedOn, keyOn, err)
	}
	opened, err := ReadStoredContent(ring, scope, keyOn, storedOn)
	if err != nil || opened != "secret text" {
		t.Fatalf("ReadStoredContent(on) = (%q, %v)", opened, err)
	}
}

func TestStoredContentJSONRoundTrip(t *testing.T) {
	t.Parallel()

	ring := testKeyRing(t, "v1", testKeyA, "")
	scope := OwnerContentScope("sessions", "task_contract", 17)
	plainJSON := []byte(`{"goal":"ship #1837","steps":["cipher","inventory"]}`)

	storedOff, keyOff, err := WriteStoredContentJSON(ContentEncryptionOff, ring, scope, plainJSON)
	if err != nil || keyOff != nil || !bytes.Equal(storedOff, plainJSON) {
		t.Fatalf("WriteStoredContentJSON(off) = (%s, %v, %v)", storedOff, keyOff, err)
	}
	readOff, err := ReadStoredContentJSON(ring, scope, nil, storedOff)
	if err != nil || !bytes.Equal(readOff, plainJSON) {
		t.Fatalf("ReadStoredContentJSON(off) = (%s, %v)", readOff, err)
	}

	storedOn, keyOn, err := WriteStoredContentJSON(ContentEncryptionOn, ring, scope, plainJSON)
	if err != nil || keyOn == nil || *keyOn != "v1" {
		t.Fatalf("WriteStoredContentJSON(on) = (%s, %v, %v)", storedOn, keyOn, err)
	}
	if !json.Valid(storedOn) {
		t.Fatalf("sealed JSONB value must be valid JSON: %s", storedOn)
	}
	if bytes.Contains(storedOn, []byte("ship #1837")) {
		t.Fatalf("sealed JSONB value leaks plaintext: %s", storedOn)
	}
	readOn, err := ReadStoredContentJSON(ring, scope, keyOn, storedOn)
	if err != nil || !bytes.Equal(readOn, plainJSON) {
		t.Fatalf("ReadStoredContentJSON(on) = (%s, %v)", readOn, err)
	}

	wrongScope := OwnerContentScope("sessions", "task_contract", 18)
	if _, err := ReadStoredContentJSON(ring, wrongScope, keyOn, storedOn); err == nil {
		t.Fatal("ReadStoredContentJSON must fail on changed owner id")
	}
}

func TestReencryptContent(t *testing.T) {
	t.Parallel()

	scope := ThreadContentScope("threads", "subject", 5)
	oldRing := testKeyRing(t, "v1", testKeyA, "")
	sealed, err := SealContent(oldRing, scope, "Incident review")
	if err != nil {
		t.Fatalf("SealContent: %v", err)
	}

	rotating := testKeyRing(t, "v2", testKeyB, "v1:"+testKeyA)
	moved, outcome, err := ReencryptContent(rotating, scope, sealed.KeyID, sealed.Value)
	if err != nil || outcome != ReencryptResealed || moved.KeyID != "v2" {
		t.Fatalf("ReencryptContent = (%+v, %q, %v)", moved, outcome, err)
	}
	if _, outcome, err := ReencryptContent(rotating, scope, moved.KeyID, moved.Value); err != nil || outcome != ReencryptCurrent {
		t.Fatalf("second ReencryptContent = (%q, %v), want current", outcome, err)
	}

	newOnly := testKeyRing(t, "v2", testKeyB, "")
	if plain, err := OpenContent(newOnly, scope, moved.KeyID, moved.Value); err != nil || plain != "Incident review" {
		t.Fatalf("OpenContent with new key only = (%q, %v)", plain, err)
	}
	if _, outcome, err := ReencryptContent(newOnly, scope, sealed.KeyID, sealed.Value); err != nil || outcome != ReencryptUnreadable {
		t.Fatalf("unreadable ReencryptContent = (%q, %v), want unreadable", outcome, err)
	}
}

func TestDeriveSubkeyAndContentFingerprint(t *testing.T) {
	t.Parallel()

	ring := testKeyRing(t, "v2", testKeyB, "v1:"+testKeyA)

	subA, err := DeriveSubkey(ring, "v2", "search_marks:owner:1")
	if err != nil || len(subA) != SecretKeySizeBytes {
		t.Fatalf("DeriveSubkey(owner:1) = (%d bytes, %v)", len(subA), err)
	}
	subB, err := DeriveSubkey(ring, "v2", "search_marks:owner:2")
	if err != nil || bytes.Equal(subA, subB) {
		t.Fatalf("distinct purposes must produce distinct subkeys")
	}
	if _, err := DeriveSubkey(ring, "missing", "search_marks"); err == nil {
		t.Fatal("expected error for unknown key id")
	}
	if _, err := DeriveSubkey(ring, "v2", " "); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for blank purpose, got %v", err)
	}

	scope1 := ThreadContentScope("messages", "content", 10)
	scope2 := ThreadContentScope("messages", "content", 11)
	fp1, err := ContentFingerprint(ring, scope1, "launch brief")
	if err != nil || len(fp1) != 64 {
		t.Fatalf("ContentFingerprint = (%q, %v)", fp1, err)
	}
	fp1Again, err := ContentFingerprint(ring, scope1, "launch brief")
	if err != nil || fp1 != fp1Again {
		t.Fatalf("ContentFingerprint must be deterministic")
	}
	fp2, err := ContentFingerprint(ring, scope2, "launch brief")
	if err != nil || fp1 == fp2 {
		t.Fatalf("different threads must produce different fingerprints")
	}
	fpOldKey, err := ContentFingerprintWithKey(ring, "v1", scope1, "launch brief")
	if err != nil || fp1 == fpOldKey {
		t.Fatalf("different keys must produce different fingerprints")
	}
}

func TestLaunchBriefFingerprints(t *testing.T) {
	t.Parallel()

	fpEmpty1, err := LaunchBriefFingerprint(SecretKeyRing{}, 10, "ship #1840")
	if err != nil || len(fpEmpty1) != 64 {
		t.Fatalf("LaunchBriefFingerprint(empty) = (%q, %v)", fpEmpty1, err)
	}
	fpEmpty2, err := LaunchBriefFingerprint(SecretKeyRing{}, 10, "ship #1840")
	if err != nil || fpEmpty1 != fpEmpty2 {
		t.Fatalf("LaunchBriefFingerprint(empty) not deterministic: %q != %q", fpEmpty1, fpEmpty2)
	}
	fpEmptyOtherThread, err := LaunchBriefFingerprint(SecretKeyRing{}, 11, "ship #1840")
	if err != nil || fpEmptyOtherThread == fpEmpty1 {
		t.Fatal("different thread IDs must yield different unkeyed fingerprints")
	}
	fpsEmpty, err := LaunchBriefFingerprints(SecretKeyRing{}, 10, "ship #1840")
	if err != nil || len(fpsEmpty) != 1 || fpsEmpty[0] != fpEmpty1 {
		t.Fatalf("LaunchBriefFingerprints(empty) = (%v, %v), want [%q]", fpsEmpty, err, fpEmpty1)
	}

	ringV1 := testKeyRing(t, "v1", testKeyA, "")
	fpV1, err := LaunchBriefFingerprint(ringV1, 10, "ship #1840")
	if err != nil || len(fpV1) != 64 || fpV1 == fpEmpty1 {
		t.Fatalf("LaunchBriefFingerprint(v1) = (%q, %v)", fpV1, err)
	}
	ringV2 := testKeyRing(t, "v2", testKeyB, "v1:"+testKeyA)
	fpV2, err := LaunchBriefFingerprint(ringV2, 10, "ship #1840")
	if err != nil || len(fpV2) != 64 || fpV2 == fpV1 {
		t.Fatalf("LaunchBriefFingerprint(v2) = (%q, %v)", fpV2, err)
	}
	fpsV2, err := LaunchBriefFingerprints(ringV2, 10, "ship #1840")
	if err != nil || len(fpsV2) != 2 {
		t.Fatalf("LaunchBriefFingerprints(v2) = (%v, %v), want 2 entries", fpsV2, err)
	}
	hasV1, hasV2 := false, false
	for _, fp := range fpsV2 {
		if fp == fpV1 {
			hasV1 = true
		}
		if fp == fpV2 {
			hasV2 = true
		}
	}
	if !hasV1 || !hasV2 {
		t.Fatalf("LaunchBriefFingerprints(v2) = %v missing v1 (%q) or v2 (%q)", fpsV2, fpV1, fpV2)
	}

	if _, err := LaunchBriefFingerprint(ringV2, 0, "brief"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for invalid threadID, got %v", err)
	}
}
