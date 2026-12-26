package main

import (
	"strings"
	"testing"
)

func TestMigrateLoadSecretKeyRingContentEncryption(t *testing.T) {
	t.Parallel()

	keyA := strings.Repeat("a1", 32)
	keyB := strings.Repeat("b2", 32)

	ring, err := loadSecretKeyRing(func(string) string { return "" })
	if err != nil {
		t.Fatalf("default off without key: %v", err)
	}
	if ring.ActiveKeyID != "v1" {
		t.Fatalf("ActiveKeyID = %q, want v1", ring.ActiveKeyID)
	}

	_, err = loadSecretKeyRing(func(k string) string {
		if k == "ODEA_CONTENT_ENCRYPTION" {
			return "on"
		}
		return ""
	})
	if err == nil {
		t.Fatal("expected error for ODEA_CONTENT_ENCRYPTION=on without ODEA_SECRET_KEY")
	}
	if !strings.Contains(err.Error(), "ODEA_CONTENT_ENCRYPTION") {
		t.Fatalf("error %q must name ODEA_CONTENT_ENCRYPTION", err.Error())
	}

	env := map[string]string{
		"ODEA_CONTENT_ENCRYPTION": "on",
		"ODEA_SECRET_KEY_ID":      "v2",
		"ODEA_SECRET_KEY":         keyB,
		"ODEA_SECRET_FORMER_KEYS": "v1:" + keyA,
	}
	ring, err = loadSecretKeyRing(func(k string) string { return env[k] })
	if err != nil {
		t.Fatalf("on with durable key and former keys: %v", err)
	}
	if ring.ActiveKeyID != "v2" || len(ring.Keys) != 2 {
		t.Fatalf("unexpected ring: active=%q len=%d", ring.ActiveKeyID, len(ring.Keys))
	}
}
