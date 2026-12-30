package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateConfiguredKeysForSamples(t *testing.T) {
	t.Parallel()

	ring, err := NewSecretKeyRingFromHex("v2", strings.Repeat("b2", 32))
	if err != nil {
		t.Fatal(err)
	}
	if err := ring.AddFormerKeys("v1:" + strings.Repeat("a1", 32)); err != nil {
		t.Fatal(err)
	}

	ephemeral, err := NewEphemeralSecretKeyRing("v1")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("no encrypted content starts without a key", func(t *testing.T) {
		t.Parallel()
		if err := ValidateConfiguredKeysForSamples(ContentKeyEphemeral, ephemeral, nil); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("ephemeral key refuses encrypted content and names ODEA_SECRET_KEY", func(t *testing.T) {
		t.Parallel()
		err := ValidateConfiguredKeysForSamples(ContentKeyEphemeral, ephemeral, []ContentKeySample{
			{Table: "messages", KeyID: "v1"},
		})
		if err == nil {
			t.Fatal("expected error for encrypted content without lasting key")
		}
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("error = %v, want ErrInvalidInput", err)
		}
		if !strings.Contains(err.Error(), "ODEA_SECRET_KEY") {
			t.Fatalf("error %q must name ODEA_SECRET_KEY", err.Error())
		}
	})

	t.Run("missing key id refuses startup and names settings", func(t *testing.T) {
		t.Parallel()
		err := ValidateConfiguredKeysForSamples(ContentKeyLasting, ring, []ContentKeySample{
			{Table: "documents", KeyID: "v0"},
		})
		if err == nil {
			t.Fatal("expected error for unknown key id")
		}
		for _, needle := range []string{"ODEA_SECRET_KEY", "ODEA_SECRET_KEY_ID", "ODEA_SECRET_FORMER_KEYS"} {
			if !strings.Contains(err.Error(), needle) {
				t.Fatalf("error %q must name %s", err.Error(), needle)
			}
		}
	})

	t.Run("active and former keys satisfy samples", func(t *testing.T) {
		t.Parallel()
		err := ValidateConfiguredKeysForSamples(ContentKeyLasting, ring, []ContentKeySample{
			{Table: "messages", KeyID: "v2"},
			{Table: "threads", KeyID: "v1"},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestContentKeyOpenFailureErrorNamesSettings(t *testing.T) {
	t.Parallel()

	err := ContentKeyOpenFailureError("messages", "v1", errors.New("cipher: message authentication failed"))
	for _, needle := range []string{"ODEA_SECRET_KEY", "ODEA_SECRET_FORMER_KEYS"} {
		if !strings.Contains(err.Error(), needle) {
			t.Fatalf("error %q must name %s", err.Error(), needle)
		}
	}
}
