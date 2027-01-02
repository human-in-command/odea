package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"odea/server/internal/adapters/localstore"
	"odea/server/internal/adapters/s3"
)

func TestParseConfigAttachmentsDirAndConflict(t *testing.T) {
	t.Parallel()

	cfg, err := parseConfig(nil, func(key string) string {
		if key == "ODEA_ATTACHMENTS_DIR" {
			return " /var/lib/odea/attachments "
		}
		return ""
	})
	if err != nil {
		t.Fatalf("parseConfig env: %v", err)
	}
	if cfg.AttachmentsDir != "/var/lib/odea/attachments" {
		t.Fatalf("AttachmentsDir = %q, want /var/lib/odea/attachments", cfg.AttachmentsDir)
	}

	cfg, err = parseConfig([]string{"--attachments-dir=/srv/odea/files"}, func(string) string { return "" })
	if err != nil {
		t.Fatalf("parseConfig flag: %v", err)
	}
	if cfg.AttachmentsDir != "/srv/odea/files" {
		t.Fatalf("AttachmentsDir = %q, want /srv/odea/files", cfg.AttachmentsDir)
	}

	_, err = parseConfig(nil, func(key string) string {
		switch key {
		case "ODEA_S3_ENDPOINT":
			return "127.0.0.1:9000"
		case "ODEA_ATTACHMENTS_DIR":
			return "/var/lib/odea/attachments"
		default:
			return ""
		}
	})
	if err == nil || !strings.Contains(err.Error(), "ODEA_S3_ENDPOINT") || !strings.Contains(err.Error(), "ODEA_ATTACHMENTS_DIR") {
		t.Fatalf("expected conflict error when both env vars are set, got %v", err)
	}

	_, err = parseConfig([]string{"--attachments-dir=/var/lib/odea/attachments"}, func(key string) string {
		if key == "ODEA_S3_ENDPOINT" {
			return "127.0.0.1:9000"
		}
		return ""
	})
	if err == nil {
		t.Fatal("expected conflict error when ODEA_S3_ENDPOINT and --attachments-dir are both set")
	}
}

func TestOpenObjectStoreSelection(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	var cleanups cleanupStack
	memStore, err := openObjectStore(ctx, config{}, logger, &cleanups)
	if err != nil {
		t.Fatalf("openObjectStore default: %v", err)
	}
	if _, ok := memStore.(*s3.MemoryObjectStore); !ok {
		t.Fatalf("default store = %T, want *s3.MemoryObjectStore", memStore)
	}

	dir := t.TempDir()
	localStore, err := openObjectStore(ctx, config{AttachmentsDir: dir}, logger, &cleanups)
	if err != nil {
		t.Fatalf("openObjectStore local: %v", err)
	}
	if _, ok := localStore.(*localstore.Store); !ok {
		t.Fatalf("local store = %T, want *localstore.Store", localStore)
	}
	if _, err := localStore.Put(ctx, "threads/1/check.txt", "text/plain", 2, bytes.NewReader([]byte("ok"))); err != nil {
		t.Fatalf("local store Put: %v", err)
	}

	reencStore, closeStore, err := openReencryptObjectStore(config{AttachmentsDir: dir})
	if err != nil {
		t.Fatalf("openReencryptObjectStore local: %v", err)
	}
	defer closeStore()
	if _, ok := reencStore.(*localstore.Store); !ok {
		t.Fatalf("reencrypt local store = %T, want *localstore.Store", reencStore)
	}
	if _, err := reencStore.Head(ctx, "threads/1/check.txt"); err != nil {
		t.Fatalf("reencrypt local store Head: %v", err)
	}

	if _, err := openObjectStore(ctx, config{S3Endpoint: "127.0.0.1:9000", AttachmentsDir: dir}, logger, &cleanups); err == nil {
		t.Fatal("openObjectStore must refuse both S3Endpoint and AttachmentsDir")
	}
	if _, _, err := openReencryptObjectStore(config{S3Endpoint: "127.0.0.1:9000", AttachmentsDir: dir}); err == nil {
		t.Fatal("openReencryptObjectStore must refuse both S3Endpoint and AttachmentsDir")
	}
}
