package main

import (
	"io"
	"log/slog"
	"strings"
	"testing"

	"odea/server/internal/domain"
)

func TestParseConfigContentEncryption(t *testing.T) {
	t.Parallel()

	key := strings.Repeat("a1", 32)

	t.Run("default off works without key", func(t *testing.T) {
		t.Parallel()
		cfg, err := parseConfig(nil, func(string) string { return "" })
		if err != nil {
			t.Fatalf("parseConfig: %v", err)
		}
		if cfg.ContentEncryption != domain.ContentEncryptionOff {
			t.Fatalf("ContentEncryption = %q, want off", cfg.ContentEncryption)
		}
	})

	t.Run("explicit off works without key", func(t *testing.T) {
		t.Parallel()
		cfg, err := parseConfig(nil, func(k string) string {
			if k == "ODEA_CONTENT_ENCRYPTION" {
				return "off"
			}
			return ""
		})
		if err != nil {
			t.Fatalf("parseConfig: %v", err)
		}
		if cfg.ContentEncryption != domain.ContentEncryptionOff {
			t.Fatalf("ContentEncryption = %q, want off", cfg.ContentEncryption)
		}
	})

	t.Run("on with durable key succeeds", func(t *testing.T) {
		t.Parallel()
		env := map[string]string{
			"ODEA_CONTENT_ENCRYPTION": "on",
			"ODEA_SECRET_KEY":         key,
		}
		cfg, err := parseConfig(nil, func(k string) string { return env[k] })
		if err != nil {
			t.Fatalf("parseConfig: %v", err)
		}
		if cfg.ContentEncryption != domain.ContentEncryptionOn {
			t.Fatalf("ContentEncryption = %q, want on", cfg.ContentEncryption)
		}
	})

	t.Run("on without durable key is refused", func(t *testing.T) {
		t.Parallel()
		env := map[string]string{
			"ODEA_CONTENT_ENCRYPTION": "on",
		}
		_, err := parseConfig(nil, func(k string) string { return env[k] })
		if err == nil {
			t.Fatal("expected error when ODEA_CONTENT_ENCRYPTION=on without ODEA_SECRET_KEY")
		}
		if !strings.Contains(err.Error(), "ODEA_CONTENT_ENCRYPTION") {
			t.Fatalf("error %q must name ODEA_CONTENT_ENCRYPTION", err.Error())
		}
	})

	t.Run("invalid mode value is refused", func(t *testing.T) {
		t.Parallel()
		env := map[string]string{
			"ODEA_CONTENT_ENCRYPTION": "auto",
			"ODEA_SECRET_KEY":         key,
		}
		_, err := parseConfig(nil, func(k string) string { return env[k] })
		if err == nil {
			t.Fatal("expected error for invalid ODEA_CONTENT_ENCRYPTION")
		}
		if !strings.Contains(err.Error(), "ODEA_CONTENT_ENCRYPTION") {
			t.Fatalf("error %q must name ODEA_CONTENT_ENCRYPTION", err.Error())
		}
	})
}

func TestLoadSecretKeysEnforcesContentEncryption(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	key := strings.Repeat("b2", 32)

	if _, err := loadSecretKeys(config{
		SecretKeyID:       "v1",
		ContentEncryption: domain.ContentEncryptionOff,
	}, logger); err != nil {
		t.Fatalf("loadSecretKeys(off, ephemeral): %v", err)
	}

	_, err := loadSecretKeys(config{
		SecretKeyID:       "v1",
		ContentEncryption: domain.ContentEncryptionOn,
	}, logger)
	if err == nil {
		t.Fatal("loadSecretKeys(on, ephemeral) must fail")
	}
	if !strings.Contains(err.Error(), "ODEA_CONTENT_ENCRYPTION") {
		t.Fatalf("error %q must name ODEA_CONTENT_ENCRYPTION", err.Error())
	}

	ring, err := loadSecretKeys(config{
		SecretKeyID:       "v1",
		SecretKeyHex:      key,
		ContentEncryption: domain.ContentEncryptionOn,
	}, logger)
	if err != nil {
		t.Fatalf("loadSecretKeys(on, lasting): %v", err)
	}
	if ring.ActiveKeyID != "v1" {
		t.Fatalf("ActiveKeyID = %q, want v1", ring.ActiveKeyID)
	}
}
