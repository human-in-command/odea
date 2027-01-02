package s3

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testattach"
)

func TestMemoryObjectStoreContract(t *testing.T) {
	t.Parallel()
	testattach.RunObjectStoreContract(t, func(*testing.T) ports.ObjectStore {
		return NewMemoryObjectStore()
	}, testattach.ObjectStoreContractOptions{PresignSupported: false})
}

func TestNewObjectStoreValidation(t *testing.T) {
	if _, err := NewObjectStore(Config{Bucket: "agora"}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for missing endpoint, got %v", err)
	}
	if _, err := NewObjectStore(Config{Endpoint: "127.0.0.1:9000"}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for missing bucket, got %v", err)
	}
}

func TestValidateObjectKey(t *testing.T) {
	valid := []string{
		"attachments/u-1/42/100/abcdef",
		"previews/t-5/100/thumb.webp",
		"simple.bin",
	}
	for _, k := range valid {
		if err := validateObjectKey(k); err != nil {
			t.Errorf("expected key %q to be valid, got %v", k, err)
		}
	}

	invalid := []string{
		"",
		"/leading/slash",
		"attachments/../secret",
		"bad\x00key",
	}
	for _, k := range invalid {
		if err := validateObjectKey(k); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("expected ErrInvalidInput for key %q, got %v", k, err)
		}
	}
}

func TestMapMinIOError(t *testing.T) {
	notFoundErr := minio.ErrorResponse{Code: "NoSuchKey", StatusCode: http.StatusNotFound}
	if err := mapMinIOError("head", "k", notFoundErr); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	otherErr := errors.New("network timeout")
	if err := mapMinIOError("head", "k", otherErr); !errors.Is(err, otherErr) {
		t.Fatalf("expected wrapped original error, got %v", err)
	}
}

func TestPresignTTLValidation(t *testing.T) {
	store, err := NewObjectStore(Config{
		Endpoint:  "127.0.0.1:9000",
		AccessKey: "test",
		SecretKey: "test",
		Bucket:    "agora",
	})
	if err != nil {
		t.Fatalf("NewObjectStore: %v", err)
	}
	defer store.CloseIdleConnections()

	if _, err := store.PresignGet(context.Background(), "a/b", 0); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for zero ttl, got %v", err)
	}
	if _, err := store.PresignGet(context.Background(), "a/b", 8*24*time.Hour); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for >7d ttl, got %v", err)
	}
}

func TestMemoryObjectStoreEncryptedPresignRefusal(t *testing.T) {
	t.Parallel()
	store := NewMemoryObjectStore()
	ctx := context.Background()

	plainKey := "threads/1/plain.txt"
	if _, err := store.Put(ctx, plainKey, "text/plain", 5, bytes.NewReader([]byte("hello"))); err != nil {
		t.Fatalf("Put plain: %v", err)
	}
	if _, err := store.PresignGet(ctx, plainKey, time.Minute); !errors.Is(err, ports.ErrUnsupported) {
		t.Fatalf("plain PresignGet = %v, want ErrUnsupported", err)
	}

	encKey := "threads/1/secret.bin"
	meta, err := store.PutEncrypted(ctx, encKey, 6, bytes.NewReader([]byte("cipher")))
	if err != nil {
		t.Fatalf("PutEncrypted: %v", err)
	}
	if !meta.Encrypted {
		t.Fatal("expected PutEncrypted meta.Encrypted = true")
	}
	headMeta, err := store.Head(ctx, encKey)
	if err != nil || !headMeta.Encrypted {
		t.Fatalf("Head encrypted = (%+v, %v)", headMeta, err)
	}
	rc, getMeta, err := store.Get(ctx, encKey)
	if err != nil || !getMeta.Encrypted {
		t.Fatalf("Get encrypted = (%+v, %v)", getMeta, err)
	}
	if _, ok := rc.(io.ReadSeeker); !ok {
		t.Fatal("expected MemoryObjectStore.Get to return io.ReadSeeker")
	}
	_ = rc.Close()

	_, err = store.PresignGet(ctx, encKey, time.Minute)
	if !errors.Is(err, ports.ErrPresignEncrypted) || !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("encrypted PresignGet = %v, want ErrPresignEncrypted / ErrConflict", err)
	}
}

func TestObjectEncryptedFromInfo(t *testing.T) {
	t.Parallel()
	if objectEncryptedFromInfo(minio.ObjectInfo{}) {
		t.Fatal("empty metadata must not be encrypted")
	}
	if !objectEncryptedFromInfo(minio.ObjectInfo{UserMetadata: map[string]string{"Odea-Encrypted": "1"}}) {
		t.Fatal("expected Odea-Encrypted=1 to be recognized")
	}
	if !objectEncryptedFromInfo(minio.ObjectInfo{UserMetadata: map[string]string{"odea-encrypted": "true"}}) {
		t.Fatal("expected odea-encrypted=true to be recognized")
	}
}
