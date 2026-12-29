package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
)

func TestStoredContentJSONWithClearKeysRoundTrip(t *testing.T) {
	t.Parallel()

	ring := testKeyRing(t, "v1", testKeyA, "")
	scope := ThreadContentScope("messages", "event_data", 42)
	col, ok := LookupStoredTextColumn("messages", "event_data")
	if !ok {
		t.Fatal("messages.event_data missing from stored text inventory")
	}

	plain := []byte(`{"action":"ready","document_id":7,"round":2,"title":"Secret launch plan","actor":{"name":"Alice"}}`)

	storedOff, keyOff, err := WriteStoredContentJSONWithClearKeys(ContentEncryptionOff, ring, scope, plain, col.ClearKeys)
	if err != nil || keyOff != nil || !bytes.Equal(storedOff, plain) {
		t.Fatalf("WriteStoredContentJSONWithClearKeys(off) = (%s, %v, %v)", storedOff, keyOff, err)
	}
	readOff, err := ReadStoredContentJSONWithClearKeys(ring, scope, nil, storedOff)
	if err != nil || !bytes.Equal(readOff, plain) {
		t.Fatalf("ReadStoredContentJSONWithClearKeys(off) = (%s, %v)", readOff, err)
	}

	storedOn, keyOn, err := WriteStoredContentJSONWithClearKeys(ContentEncryptionOn, ring, scope, plain, col.ClearKeys)
	if err != nil || keyOn == nil || *keyOn != "v1" {
		t.Fatalf("WriteStoredContentJSONWithClearKeys(on) = (%s, %v, %v)", storedOn, keyOn, err)
	}
	if bytes.Contains(storedOn, []byte("Secret launch plan")) || bytes.Contains(storedOn, []byte("Alice")) {
		t.Fatalf("sealed json envelope leaks non-clear keys: %s", storedOn)
	}

	var env map[string]json.RawMessage
	if err := json.Unmarshal(storedOn, &env); err != nil {
		t.Fatalf("unmarshal stored envelope: %v", err)
	}
	for _, wantClear := range []string{"action", "document_id", "round", "_sealed"} {
		if _, exists := env[wantClear]; !exists {
			t.Fatalf("stored envelope missing %q: %s", wantClear, storedOn)
		}
	}
	for _, forbidden := range []string{"title", "actor"} {
		if _, exists := env[forbidden]; exists {
			t.Fatalf("stored envelope exposed non-clear key %q: %s", forbidden, storedOn)
		}
	}

	opened, err := ReadStoredContentJSONWithClearKeys(ring, scope, keyOn, storedOn)
	if err != nil {
		t.Fatalf("ReadStoredContentJSONWithClearKeys(on): %v", err)
	}
	assertJSONObjectEqual(t, opened, plain)
}

func TestStoredContentJSONWithClearKeysClearOnlyAndEmptyObject(t *testing.T) {
	t.Parallel()

	ring := testKeyRing(t, "v1", testKeyA, "")
	scope := ThreadContentScope("messages", "event_data", 99)
	clearKeys := []string{"confirmed", "document_id"}

	for name, plain := range map[string][]byte{
		"clear-only": []byte(`{"confirmed":true,"document_id":12}`),
		"empty-obj":  []byte(`{}`),
	} {
		t.Run(name, func(t *testing.T) {
			stored, keyID, err := WriteStoredContentJSONWithClearKeys(ContentEncryptionOn, ring, scope, plain, clearKeys)
			if err != nil {
				t.Fatalf("WriteStoredContentJSONWithClearKeys: %v", err)
			}
			if keyID == nil || *keyID != "v1" {
				t.Fatalf("keyID = %v, want v1", keyID)
			}
			var env map[string]json.RawMessage
			if err := json.Unmarshal(stored, &env); err != nil {
				t.Fatalf("unmarshal envelope: %v", err)
			}
			if _, ok := env["_sealed"]; !ok {
				t.Fatalf("envelope must carry _sealed for MAC/AAD verification: %s", stored)
			}
			opened, err := ReadStoredContentJSONWithClearKeys(ring, scope, keyID, stored)
			if err != nil {
				t.Fatalf("ReadStoredContentJSONWithClearKeys: %v", err)
			}
			assertJSONObjectEqual(t, opened, plain)

			wrongScope := ThreadContentScope("messages", "event_data", 100)
			if _, err := ReadStoredContentJSONWithClearKeys(ring, wrongScope, keyID, stored); err == nil {
				t.Fatal("expected MAC/AAD verification failure on wrong thread scope")
			}
		})
	}
}

func TestStoredContentJSONWithClearKeysNonObjectAndErrors(t *testing.T) {
	t.Parallel()

	ring := testKeyRing(t, "v2", testKeyB, "v1:"+testKeyA)
	scope := ThreadContentScope("messages", "event_data", 7)

	for name, plain := range map[string][]byte{
		"null":   []byte(`null`),
		"array":  []byte(`["a","b"]`),
		"scalar": []byte(`"hello"`),
		"number": []byte(`123`),
	} {
		t.Run(name, func(t *testing.T) {
			stored, keyID, err := WriteStoredContentJSONWithClearKeys(ContentEncryptionOn, ring, scope, plain, []string{"action"})
			if err != nil || keyID == nil || *keyID != "v2" {
				t.Fatalf("WriteStoredContentJSONWithClearKeys(%s) = (%s, %v, %v)", name, stored, keyID, err)
			}
			opened, err := ReadStoredContentJSONWithClearKeys(ring, scope, keyID, stored)
			if err != nil || !bytes.Equal(opened, plain) {
				t.Fatalf("ReadStoredContentJSONWithClearKeys(%s) = (%s, %v), want %s", name, opened, err, plain)
			}
		})
	}

	keyV2 := "v2"
	for name, bad := range map[string][]byte{
		"missing _sealed":  []byte(`{"action":"ready"}`),
		"non-string seal":  []byte(`{"action":"ready","_sealed":42}`),
		"corrupt seal":     []byte(`{"action":"ready","_sealed":"not-base64!!!"}`),
		"plain array":      []byte(`["unencrypted"]`),
		"empty bytes":      []byte(``),
		"invalid json obj": []byte(`{"broken":`),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ReadStoredContentJSONWithClearKeys(ring, scope, &keyV2, bad); err == nil {
				t.Fatalf("expected error for %s", name)
			}
		})
	}

	if _, _, err := WriteStoredContentJSONWithClearKeys(ContentEncryptionOn, ring, scope, []byte(`{"a":1}`), []string{"_sealed"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("reserved _sealed clear key error = %v, want ErrInvalidInput", err)
	}
	if _, _, err := WriteStoredContentJSONWithClearKeys("invalid", ring, scope, []byte(`{"a":1}`), nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid mode error = %v, want ErrInvalidInput", err)
	}

	oldRing := testKeyRing(t, "v1", testKeyA, "")
	oldStored, oldKey, err := WriteStoredContentJSONWithClearKeys(ContentEncryptionOn, oldRing, scope, []byte(`{"action":"x","secret":"kept"}`), []string{"action"})
	if err != nil {
		t.Fatalf("write with v1: %v", err)
	}
	openedOld, err := ReadStoredContentJSONWithClearKeys(ring, scope, oldKey, oldStored)
	if err != nil {
		t.Fatalf("read v1 with v2 ring: %v", err)
	}
	assertJSONObjectEqual(t, openedOld, []byte(`{"action":"x","secret":"kept"}`))
}

func assertJSONObjectEqual(t *testing.T, got, want []byte) {
	t.Helper()
	var gMap, wMap map[string]json.RawMessage
	if err := json.Unmarshal(got, &gMap); err != nil {
		t.Fatalf("unmarshal got %s: %v", got, err)
	}
	if err := json.Unmarshal(want, &wMap); err != nil {
		t.Fatalf("unmarshal want %s: %v", want, err)
	}
	if len(gMap) != len(wMap) {
		t.Fatalf("json keys differ: got %s, want %s", got, want)
	}
	for key, wantVal := range wMap {
		gotVal, ok := gMap[key]
		if !ok {
			t.Fatalf("missing key %q in got %s (want %s)", key, got, want)
		}
		var gCanon, wCanon bytes.Buffer
		_ = json.Compact(&gCanon, gotVal)
		_ = json.Compact(&wCanon, wantVal)
		if !bytes.Equal(gCanon.Bytes(), wCanon.Bytes()) {
			t.Fatalf("key %q = %s, want %s", key, gCanon.String(), wCanon.String())
		}
	}
}
