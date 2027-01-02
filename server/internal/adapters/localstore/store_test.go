package localstore_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"odea/server/internal/adapters/localstore"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testattach"
)

func TestLocalStoreObjectStoreContract(t *testing.T) {
	t.Parallel()
	testattach.RunObjectStoreContract(t, func(t *testing.T) ports.ObjectStore {
		t.Helper()
		store, err := localstore.New(t.TempDir())
		if err != nil {
			t.Fatalf("localstore.New: %v", err)
		}
		return store
	}, testattach.ObjectStoreContractOptions{PresignSupported: false})
}

func TestLocalStorePersistsAcrossReopen(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	ctx := context.Background()

	first, err := localstore.New(root)
	if err != nil {
		t.Fatalf("first New: %v", err)
	}
	plainMeta, err := first.Put(ctx, "threads/1/note.txt", "text/plain", 11, bytes.NewReader([]byte("persisted!!")))
	if err != nil {
		t.Fatalf("Put plain: %v", err)
	}
	encMeta, err := first.PutEncrypted(ctx, "threads/1/secret.bin", 6, bytes.NewReader([]byte("cipher")))
	if err != nil {
		t.Fatalf("PutEncrypted: %v", err)
	}

	reopened, err := localstore.New(root)
	if err != nil {
		t.Fatalf("reopened New: %v", err)
	}
	headPlain, err := reopened.Head(ctx, "threads/1/note.txt")
	if err != nil || headPlain != plainMeta {
		t.Fatalf("reopened Head plain = (%+v, %v), want %+v", headPlain, err, plainMeta)
	}
	reader, getPlain, err := reopened.Get(ctx, "threads/1/note.txt")
	if err != nil {
		t.Fatalf("reopened Get plain: %v", err)
	}
	raw, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil || string(raw) != "persisted!!" || getPlain != plainMeta {
		t.Fatalf("reopened Get plain = (%q, %+v, %v)", string(raw), getPlain, err)
	}

	headEnc, err := reopened.Head(ctx, "threads/1/secret.bin")
	if err != nil || headEnc != encMeta || !headEnc.Encrypted {
		t.Fatalf("reopened Head encrypted = (%+v, %v)", headEnc, err)
	}
	if _, err := reopened.PresignGet(ctx, "threads/1/secret.bin", time.Minute); !errors.Is(err, ports.ErrPresignEncrypted) {
		t.Fatalf("reopened PresignGet encrypted = %v, want ErrPresignEncrypted", err)
	}
}

func TestLocalStoreRootValidation(t *testing.T) {
	t.Parallel()
	if _, err := localstore.New(""); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("empty root = %v, want ErrInvalidInput", err)
	}
	if _, err := localstore.New("   "); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank root = %v, want ErrInvalidInput", err)
	}
	filePath := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(filePath, []byte("x"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := localstore.New(filePath); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("file root = %v, want ErrInvalidInput", err)
	}
}

func TestLocalStoreRefusesTraversalAndDriveKeys(t *testing.T) {
	t.Parallel()
	store, err := localstore.New(t.TempDir())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()
	badKeys := []string{
		"",
		"/",
		"/etc/passwd",
		"threads/1/",
		"threads//1/file.txt",
		".",
		"..",
		"../escape",
		"threads/../escape",
		"threads/./file.txt",
		`threads\1\file.txt`,
		`..\escape`,
		"C:file.txt",
		"C:/Windows/win.ini",
		"threads/bad\x00name",
		"threads/bad\nname",
		"CON",
		"threads/NUL.txt",
		"threads/trailing.",
		"threads/trailing ",
	}
	for _, badKey := range badKeys {
		if _, err := store.Put(ctx, badKey, "text/plain", 1, bytes.NewReader([]byte("x"))); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("Put(%q) = %v, want ErrInvalidInput", badKey, err)
		}
		if reader, _, err := store.Get(ctx, badKey); !errors.Is(err, domain.ErrInvalidInput) {
			if reader != nil {
				_ = reader.Close()
			}
			t.Errorf("Get(%q) = %v, want ErrInvalidInput", badKey, err)
		}
		if _, err := store.Head(ctx, badKey); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("Head(%q) = %v, want ErrInvalidInput", badKey, err)
		}
		if err := store.Delete(ctx, badKey); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("Delete(%q) = %v, want ErrInvalidInput", badKey, err)
		}
	}
}

type failingReader struct {
	err error
}

func (f failingReader) Read([]byte) (int, error) {
	return 0, f.err
}

func TestLocalStoreCleansTempFilesOnWriteError(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := localstore.New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()
	boom := errors.New("stream broken")
	if _, err := store.Put(ctx, "threads/9/broken.bin", "application/octet-stream", -1, failingReader{err: boom}); !errors.Is(err, boom) {
		t.Fatalf("Put failing reader = %v, want %v", err, boom)
	}
	if _, err := store.Head(ctx, "threads/9/broken.bin"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Head after failed Put = %v, want ErrNotFound", err)
	}
	entries, err := os.ReadDir(filepath.Join(root, ".tmp"))
	if err != nil {
		t.Fatalf("ReadDir .tmp: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("leftover temp files after failed Put: %d", len(entries))
	}
}

func testObjectDiskPaths(root string, key string) (string, string, string, string) {
	sum := sha256.Sum256([]byte(key))
	digest := hex.EncodeToString(sum[:])
	shard := digest[:2]
	dataDir := filepath.Join(root, "objects", shard)
	dataFile := filepath.Join(dataDir, digest)
	metaDir := filepath.Join(root, "meta", shard)
	metaFile := filepath.Join(metaDir, digest+".json")
	return dataDir, dataFile, metaDir, metaFile
}

func TestLocalStoreRefusesMetadataKeyMismatch(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := localstore.New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()
	key := "threads/3/doc.txt"
	if _, err := store.Put(ctx, key, "text/plain", 4, bytes.NewReader([]byte("body"))); err != nil {
		t.Fatalf("Put: %v", err)
	}
	_, _, _, metaPath := testObjectDiskPaths(root, key)
	tampered := []byte(`{"key":"threads/9/other.txt","content_type":"text/plain","size_bytes":4,"sha256":"","encrypted":false}`)
	if err := os.WriteFile(metaPath, tampered, 0o600); err != nil {
		t.Fatalf("WriteFile tampered meta: %v", err)
	}
	if _, err := store.Head(ctx, key); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("Head with mismatched metadata key = %v, want ErrInvalidInput", err)
	}
	if reader, _, err := store.Get(ctx, key); !errors.Is(err, domain.ErrInvalidInput) {
		if reader != nil {
			_ = reader.Close()
		}
		t.Fatalf("Get with mismatched metadata key = %v, want ErrInvalidInput", err)
	}
	if _, err := store.PresignGet(ctx, key, time.Minute); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("PresignGet with mismatched metadata key = %v, want ErrInvalidInput", err)
	}
}

func TestLocalStoreSeparatesKeysDifferingOnlyByCase(t *testing.T) {
	t.Parallel()
	store, err := localstore.New(t.TempDir())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()
	if _, err := store.Put(ctx, "threads/1/Doc.txt", "text/plain", 5, bytes.NewReader([]byte("UPPER"))); err != nil {
		t.Fatalf("Put upper: %v", err)
	}
	if _, err := store.Put(ctx, "threads/1/doc.txt", "text/plain", 5, bytes.NewReader([]byte("lower"))); err != nil {
		t.Fatalf("Put lower: %v", err)
	}
	upperReader, _, err := store.Get(ctx, "threads/1/Doc.txt")
	if err != nil {
		t.Fatalf("Get upper: %v", err)
	}
	upperBytes, _ := io.ReadAll(upperReader)
	_ = upperReader.Close()
	lowerReader, _, err := store.Get(ctx, "threads/1/doc.txt")
	if err != nil {
		t.Fatalf("Get lower: %v", err)
	}
	lowerBytes, _ := io.ReadAll(lowerReader)
	_ = lowerReader.Close()
	if string(upperBytes) != "UPPER" || string(lowerBytes) != "lower" {
		t.Fatalf("case-sensitive keys collided: upper=%q lower=%q", string(upperBytes), string(lowerBytes))
	}
}
