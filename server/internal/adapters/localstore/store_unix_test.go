//go:build !windows

package localstore_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"odea/server/internal/adapters/localstore"
	"odea/server/internal/domain"
)

func TestLocalStoreOwnerOnlyPermissions(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "attachments")
	store, err := localstore.New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()
	if _, err := store.Put(ctx, "threads/42/doc.txt", "text/plain", 4, bytes.NewReader([]byte("data"))); err != nil {
		t.Fatalf("Put: %v", err)
	}

	dirPaths := []string{
		root,
		filepath.Join(root, "objects"),
		filepath.Join(root, "objects", "threads"),
		filepath.Join(root, "objects", "threads", "42"),
		filepath.Join(root, "meta"),
		filepath.Join(root, "meta", "threads"),
		filepath.Join(root, "meta", "threads", "42"),
		filepath.Join(root, ".tmp"),
	}
	for _, dirPath := range dirPaths {
		info, err := os.Stat(dirPath)
		if err != nil {
			t.Fatalf("Stat(%s): %v", dirPath, err)
		}
		if perm := info.Mode().Perm(); perm != 0o700 {
			t.Errorf("dir %s perm = %o, want 700", dirPath, perm)
		}
	}

	filePaths := []string{
		filepath.Join(root, "objects", "threads", "42", "doc.txt"),
		filepath.Join(root, "meta", "threads", "42", "doc.txt.json"),
	}
	for _, filePath := range filePaths {
		info, err := os.Stat(filePath)
		if err != nil {
			t.Fatalf("Stat(%s): %v", filePath, err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("file %s perm = %o, want 600", filePath, perm)
		}
	}
}

func TestLocalStoreRefusesSymlinksInsideRoot(t *testing.T) {
	t.Parallel()
	outside := t.TempDir()
	secretFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secretFile, []byte("outside-secret"), 0o600); err != nil {
		t.Fatalf("WriteFile outside: %v", err)
	}

	linkRoot := filepath.Join(t.TempDir(), "root-link")
	if err := os.Symlink(outside, linkRoot); err != nil {
		t.Fatalf("Symlink root: %v", err)
	}
	if _, err := localstore.New(linkRoot); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("symlink root = %v, want ErrInvalidInput", err)
	}

	root := t.TempDir()
	store, err := localstore.New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()

	escapeDir := filepath.Join(root, "objects", "escape")
	if err := os.Symlink(outside, escapeDir); err != nil {
		t.Fatalf("Symlink dir: %v", err)
	}
	if _, err := store.Put(ctx, "escape/payload.txt", "text/plain", 4, bytes.NewReader([]byte("nope"))); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("Put through symlink dir = %v, want ErrInvalidInput", err)
	}
	if reader, _, err := store.Get(ctx, "escape/secret.txt"); !errors.Is(err, domain.ErrInvalidInput) {
		if reader != nil {
			_ = reader.Close()
		}
		t.Fatalf("Get through symlink dir = %v, want ErrInvalidInput", err)
	}
	if _, err := store.Head(ctx, "escape/secret.txt"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("Head through symlink dir = %v, want ErrInvalidInput", err)
	}
	if err := store.Delete(ctx, "escape/secret.txt"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("Delete through symlink dir = %v, want ErrInvalidInput", err)
	}
	if _, err := store.PresignGet(ctx, "escape/secret.txt", time.Minute); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("PresignGet through symlink dir = %v, want ErrInvalidInput", err)
	}

	if _, err := store.Put(ctx, "threads/1/file.txt", "text/plain", 2, bytes.NewReader([]byte("ok"))); err != nil {
		t.Fatalf("Put valid: %v", err)
	}
	dataFile := filepath.Join(root, "objects", "threads", "1", "file.txt")
	if err := os.Remove(dataFile); err != nil {
		t.Fatalf("Remove dataFile: %v", err)
	}
	if err := os.Symlink(secretFile, dataFile); err != nil {
		t.Fatalf("Symlink dataFile: %v", err)
	}
	if reader, _, err := store.Get(ctx, "threads/1/file.txt"); !errors.Is(err, domain.ErrInvalidInput) {
		if reader != nil {
			_ = reader.Close()
		}
		t.Fatalf("Get symlinked object = %v, want ErrInvalidInput", err)
	}
	if _, err := store.Head(ctx, "threads/1/file.txt"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("Head symlinked object = %v, want ErrInvalidInput", err)
	}

	metaFile := filepath.Join(root, "meta", "threads", "1", "file.txt.json")
	if err := os.Remove(metaFile); err != nil {
		t.Fatalf("Remove metaFile: %v", err)
	}
	if err := os.Symlink(secretFile, metaFile); err != nil {
		t.Fatalf("Symlink metaFile: %v", err)
	}
	if _, err := store.Head(ctx, "threads/1/file.txt"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("Head symlinked meta = %v, want ErrInvalidInput", err)
	}
}
