package domain

import (
	"errors"
	"strings"
	"testing"
)

var (
	testKeyA = strings.Repeat("a1", 32)
	testKeyB = strings.Repeat("b2", 32)
)

func testKeyRing(t *testing.T, keyID, hexKey, former string) SecretKeyRing {
	t.Helper()
	ring, err := NewSecretKeyRingFromHex(keyID, hexKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := ring.AddFormerKeys(former); err != nil {
		t.Fatal(err)
	}
	return ring
}

func TestContentKeyStateOf(t *testing.T) {
	for configured, want := range map[string]ContentKeyState{
		"":       ContentKeyEphemeral,
		"  ":     ContentKeyEphemeral,
		testKeyA: ContentKeyLasting,
	} {
		if got := ContentKeyStateOf(configured); got != want {
			t.Errorf("ContentKeyStateOf(%q) = %q, want %q", configured, got, want)
		}
	}
}

func TestReplacingTheContentKey(t *testing.T) {
	aad := SecretAAD(7)
	written, err := SealSecret(testKeyRing(t, "v1", testKeyA, ""), aad, []byte("payload"))
	if err != nil {
		t.Fatal(err)
	}

	during := testKeyRing(t, "v2", testKeyB, "v1:"+testKeyA)
	if plain, err := OpenSecret(during, aad, written); err != nil || string(plain) != "payload" {
		t.Fatalf("read with B active and A former: %q, %v", plain, err)
	}
	moved, outcome, err := ReencryptSecret(during, aad, written)
	if err != nil || outcome != ReencryptResealed || moved.KeyID != "v2" {
		t.Fatalf("re-encrypt: %q %q %v", outcome, moved.KeyID, err)
	}
	if _, outcome, _ := ReencryptSecret(during, aad, moved); outcome != ReencryptCurrent {
		t.Errorf("second pass = %q, want current", outcome)
	}
	after := testKeyRing(t, "v2", testKeyB, "")
	if plain, err := OpenSecret(after, aad, moved); err != nil || string(plain) != "payload" {
		t.Fatalf("read with B alone: %q, %v", plain, err)
	}
}

func TestReencryptSecretUnreadable(t *testing.T) {
	aad := SecretAAD(7)
	written, err := SealSecret(testKeyRing(t, "v1", testKeyA, ""), aad, []byte("payload"))
	if err != nil {
		t.Fatal(err)
	}
	for name, ring := range map[string]SecretKeyRing{
		"former key not declared":          testKeyRing(t, "v2", testKeyB, ""),
		"key changed under the same id":    testKeyRing(t, "v1", testKeyB, ""),
		"wrong key under the former's id ": testKeyRing(t, "v2", testKeyB, "v1:"+testKeyB),
	} {
		if _, outcome, err := ReencryptSecret(ring, aad, written); outcome != ReencryptUnreadable || err != nil {
			t.Errorf("%s: %q, %v", name, outcome, err)
		}
	}
}

func TestAddFormerKeysRefusals(t *testing.T) {
	for name, list := range map[string]string{
		"no separator":    testKeyA,
		"swapped parts":   testKeyA + ":v0",
		"empty id":        ":" + testKeyA,
		"not hexadecimal": "v0:" + strings.Repeat("zz", 32),
		"short key":       "v0:" + testKeyA[:32],
		"active id":       "v1:" + testKeyA,
		"repeated id":     "v0:" + testKeyA + ",v0:" + testKeyB,
	} {
		ring, err := NewSecretKeyRingFromHex("v1", testKeyB)
		if err != nil {
			t.Fatal(err)
		}
		err = ring.AddFormerKeys(list)
		if !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: error = %v, want ErrInvalidInput", name, err)
			continue
		}
		for _, secret := range []string{testKeyA[:8], testKeyB[:8], "zzzz"} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("%s: error quotes the entry: %v", name, err)
			}
		}
	}
}

func TestAddFormerKeysBlankEntries(t *testing.T) {
	ring := testKeyRing(t, "v3", testKeyB, " v1:"+testKeyA+" , ,v2:"+testKeyB+",")
	if len(ring.Keys) != 3 || ring.ActiveKeyID != "v3" {
		t.Fatalf("keys = %d, active = %q", len(ring.Keys), ring.ActiveKeyID)
	}
}
