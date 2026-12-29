package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
)

func TestReencryptRefusesBadConfiguration(t *testing.T) {
	key := strings.Repeat("a1", 32)
	for name, env := range map[string]map[string]string{
		"no lasting key": {"ODEA_DATABASE_URL": "postgres://db.invalid/odea"},
		"no database":    {"ODEA_SECRET_KEY": key},
		"bad former key": {"ODEA_DATABASE_URL": "postgres://db.invalid/odea", "ODEA_SECRET_KEY": key, "ODEA_SECRET_FORMER_KEYS": "v1:" + key},
	} {
		var out bytes.Buffer
		logger := slog.New(slog.NewTextHandler(&out, nil))
		code := runReencrypt(context.Background(), nil, func(k string) string { return env[k] }, logger)
		if code != reencryptBadConfig {
			t.Errorf("%s: exit = %d, want %d", name, code, reencryptBadConfig)
		}
		if strings.Contains(out.String(), key[:8]) {
			t.Errorf("%s: the log quotes a key: %s", name, out.String())
		}
	}
}

func TestReencryptExitCode(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	for name, tc := range map[string]struct {
		report contentapp.ReencryptReport
		err    error
		want   int
	}{
		"done":            {report: contentapp.ReencryptReport{Resealed: 2, Gone: 1}, want: reencryptDone},
		"decrypted":       {report: contentapp.ReencryptReport{Decrypted: 5, Current: 1}, want: reencryptDone},
		"unreadable rows": {report: contentapp.ReencryptReport{Unreadable: 1}, want: reencryptIncomplete},
		"interrupted":     {err: errors.New("connection lost"), want: reencryptIncomplete},
	} {
		if got := finishReencrypt(logger, tc.report, tc.err); got != tc.want {
			t.Errorf("%s: exit = %d, want %d", name, got, tc.want)
		}
	}
}

func TestParseConfigReadsFormerKeys(t *testing.T) {
	cfg, err := parseConfig(nil, func(k string) string {
		if k == "ODEA_SECRET_FORMER_KEYS" {
			return " v1:abc "
		}
		return ""
	})
	if err != nil || cfg.SecretFormerKeys != "v1:abc" {
		t.Fatalf("former keys = %q, %v", cfg.SecretFormerKeys, err)
	}
}

func TestParseConfigTracksExplicitContentEncryption(t *testing.T) {
	key := strings.Repeat("a1", 32)
	implicitCfg, err := parseConfig(nil, func(name string) string {
		if name == "ODEA_SECRET_KEY" {
			return key
		}
		return ""
	})
	if err != nil || implicitCfg.ContentEncryptionExplicit || implicitCfg.ContentEncryption != domain.ContentEncryptionOff {
		t.Fatalf("implicit config = (%+v, %v)", implicitCfg, err)
	}

	explicitOff, err := parseConfig(nil, func(name string) string {
		switch name {
		case "ODEA_SECRET_KEY":
			return key
		case "ODEA_CONTENT_ENCRYPTION":
			return "off"
		default:
			return ""
		}
	})
	if err != nil || !explicitOff.ContentEncryptionExplicit || explicitOff.ContentEncryption != domain.ContentEncryptionOff {
		t.Fatalf("explicit off config = (%+v, %v)", explicitOff, err)
	}

	explicitOn, err := parseConfig(nil, func(name string) string {
		switch name {
		case "ODEA_SECRET_KEY":
			return key
		case "ODEA_CONTENT_ENCRYPTION":
			return "on"
		default:
			return ""
		}
	})
	if err != nil || !explicitOn.ContentEncryptionExplicit || explicitOn.ContentEncryption != domain.ContentEncryptionOn {
		t.Fatalf("explicit on config = (%+v, %v)", explicitOn, err)
	}
}
