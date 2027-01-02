package testattach

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type ObjectStoreContractOptions struct {
	PresignSupported bool
}

func RunObjectStoreContract(t *testing.T, newStore func(*testing.T) ports.ObjectStore, opts ObjectStoreContractOptions) {
	t.Helper()

	t.Run("plain lifecycle", func(t *testing.T) {
		store := newStore(t)
		verifyPlainLifecycle(t, store, opts)
	})

	t.Run("overwrite and defaults", func(t *testing.T) {
		store := newStore(t)
		verifyOverwriteAndDefaults(t, store)
	})

	t.Run("encrypted lifecycle", func(t *testing.T) {
		store := newStore(t)
		verifyEncryptedLifecycle(t, store)
	})

	t.Run("invalid input refusals", func(t *testing.T) {
		store := newStore(t)
		verifyInvalidInputRefusals(t, store)
	})
}

func verifyPlainLifecycle(t *testing.T, store ports.ObjectStore, opts ObjectStoreContractOptions) {
	t.Helper()
	ctx := context.Background()
	payload := []byte("hello odea shared objectstore contract payload")
	sumBytes := sha256.Sum256(payload)
	wantSHA := hex.EncodeToString(sumBytes[:])
	key := "threads/42/contract-" + wantSHA[:16] + ".txt"

	meta, err := store.Put(ctx, key, "text/plain; charset=utf-8", int64(len(payload)), bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if meta.Key != key || meta.SizeBytes != int64(len(payload)) || meta.SHA256 != wantSHA || meta.ContentType != "text/plain; charset=utf-8" || meta.Encrypted {
		t.Fatalf("unexpected Put meta: %+v", meta)
	}

	headMeta, err := store.Head(ctx, key)
	if err != nil {
		t.Fatalf("Head: %v", err)
	}
	if headMeta.SizeBytes != int64(len(payload)) || headMeta.ContentType != "text/plain; charset=utf-8" || headMeta.Encrypted {
		t.Fatalf("unexpected Head meta: %+v", headMeta)
	}
	if headMeta.SHA256 != "" && headMeta.SHA256 != wantSHA {
		t.Fatalf("Head SHA256 = %q, want %q", headMeta.SHA256, wantSHA)
	}

	reader, getMeta, err := store.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	seeker, ok := reader.(io.ReadSeeker)
	if !ok {
		_ = reader.Close()
		t.Fatal("expected Get reader to implement io.ReadSeeker")
	}
	if _, err := seeker.Seek(6, io.SeekStart); err != nil {
		_ = reader.Close()
		t.Fatalf("Seek middle: %v", err)
	}
	sliceBuf := make([]byte, 4)
	if _, err := io.ReadFull(seeker, sliceBuf); err != nil {
		_ = reader.Close()
		t.Fatalf("ReadFull middle: %v", err)
	}
	if string(sliceBuf) != "odea" {
		_ = reader.Close()
		t.Fatalf("range read = %q, want odea", string(sliceBuf))
	}
	if _, err := seeker.Seek(0, io.SeekStart); err != nil {
		_ = reader.Close()
		t.Fatalf("Seek start: %v", err)
	}
	gotBytes, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(gotBytes, payload) || getMeta.SizeBytes != int64(len(payload)) || getMeta.Encrypted {
		t.Fatalf("Get mismatch: len=%d meta=%+v", len(gotBytes), getMeta)
	}

	verifyPlainPresign(t, ctx, store, key, payload, opts.PresignSupported)

	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Head(ctx, key); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Head after Delete = %v, want ErrNotFound", err)
	}
	if missingReader, _, err := store.Get(ctx, key); !errors.Is(err, domain.ErrNotFound) {
		if missingReader != nil {
			_ = missingReader.Close()
		}
		t.Fatalf("Get after Delete = %v, want ErrNotFound", err)
	}
	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("idempotent Delete: %v", err)
	}
}

func verifyPlainPresign(t *testing.T, ctx context.Context, store ports.ObjectStore, key string, payload []byte, supported bool) {
	t.Helper()
	presignedURL, err := store.PresignGet(ctx, key, 2*time.Minute)
	if !supported {
		if !errors.Is(err, ports.ErrUnsupported) {
			t.Fatalf("PresignGet plain = %v, want ErrUnsupported", err)
		}
		return
	}
	if err != nil {
		t.Fatalf("PresignGet plain: %v", err)
	}
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	client := &http.Client{Timeout: 5 * time.Second, Transport: transport}
	resp, err := client.Get(presignedURL)
	if err != nil {
		t.Fatalf("HTTP GET presigned URL: %v", err)
	}
	body, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || readErr != nil || !bytes.Equal(body, payload) {
		t.Fatalf("presigned GET mismatch: status=%d err=%v len=%d", resp.StatusCode, readErr, len(body))
	}
}

func verifyOverwriteAndDefaults(t *testing.T, store ports.ObjectStore) {
	t.Helper()
	ctx := context.Background()
	key := "threads/7/overwrite.bin"
	firstMeta, err := store.Put(ctx, key, "", 5, bytes.NewReader([]byte("first")))
	if err != nil {
		t.Fatalf("Put first: %v", err)
	}
	if firstMeta.ContentType != "application/octet-stream" || firstMeta.SizeBytes != 5 {
		t.Fatalf("unexpected default meta: %+v", firstMeta)
	}

	secondPayload := []byte("second-longer-payload")
	secondMeta, err := store.Put(ctx, key, "application/pdf", int64(len(secondPayload)), bytes.NewReader(secondPayload))
	if err != nil {
		t.Fatalf("Put second: %v", err)
	}
	if secondMeta.ContentType != "application/pdf" || secondMeta.SizeBytes != int64(len(secondPayload)) {
		t.Fatalf("unexpected overwritten meta: %+v", secondMeta)
	}
	reader, getMeta, err := store.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get overwritten: %v", err)
	}
	got, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil || !bytes.Equal(got, secondPayload) || getMeta.ContentType != "application/pdf" {
		t.Fatalf("overwritten Get mismatch: got=%q meta=%+v err=%v", string(got), getMeta, err)
	}
	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("Delete overwritten: %v", err)
	}
}

func verifyEncryptedLifecycle(t *testing.T, store ports.ObjectStore) {
	t.Helper()
	ctx := context.Background()
	ring, err := domain.NewSecretKeyRingFromHex("v1", strings.Repeat("a1", 32))
	if err != nil {
		t.Fatalf("NewSecretKeyRingFromHex: %v", err)
	}
	encKey := "threads/42/encrypted-contract.bin"
	encScope := domain.AttachmentStreamScope{ThreadID: 42, ObjectKey: encKey}
	plain := bytes.Repeat([]byte("chunked-contract-encryption-"), 4000)
	encReader, err := domain.NewEncryptedAttachmentReader(ring, encScope, bytes.NewReader(plain))
	if err != nil {
		t.Fatalf("NewEncryptedAttachmentReader: %v", err)
	}
	encSize := domain.EncryptedAttachmentSize(int64(len(plain)), domain.AttachmentChunkPlainSize)
	encMeta, err := store.PutEncrypted(ctx, encKey, encSize, encReader)
	if err != nil {
		t.Fatalf("PutEncrypted: %v", err)
	}
	if !encMeta.Encrypted || encMeta.SizeBytes != encSize {
		t.Fatalf("unexpected encrypted meta: %+v", encMeta)
	}
	headMeta, err := store.Head(ctx, encKey)
	if err != nil || !headMeta.Encrypted || headMeta.SizeBytes != encSize {
		t.Fatalf("Head encrypted = (%+v, %v)", headMeta, err)
	}
	if _, err := store.PresignGet(ctx, encKey, 2*time.Minute); !errors.Is(err, ports.ErrPresignEncrypted) || !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("PresignGet encrypted = %v, want ErrPresignEncrypted / ErrConflict", err)
	}
	rawReader, rawMeta, err := store.Get(ctx, encKey)
	if err != nil || !rawMeta.Encrypted {
		if rawReader != nil {
			_ = rawReader.Close()
		}
		t.Fatalf("Get encrypted = (%+v, %v)", rawMeta, err)
	}
	decReader, err := domain.OpenEncryptedAttachmentStream(ring, "v1", encScope, int64(len(plain)), rawMeta.SizeBytes, rawReader)
	if err != nil {
		_ = rawReader.Close()
		t.Fatalf("OpenEncryptedAttachmentStream: %v", err)
	}
	defer func() { _ = decReader.Close() }()

	seeker, ok := decReader.(io.ReadSeeker)
	if !ok {
		t.Fatal("expected decrypted reader to implement io.ReadSeeker")
	}
	if _, err := seeker.Seek(40000, io.SeekStart); err != nil {
		t.Fatalf("Seek decrypted range: %v", err)
	}
	rangeBuf := make([]byte, 128)
	if _, err := io.ReadFull(seeker, rangeBuf); err != nil {
		t.Fatalf("ReadFull decrypted range: %v", err)
	}
	if !bytes.Equal(rangeBuf, plain[40000:40128]) {
		t.Fatal("decrypted range read mismatch")
	}
	if _, err := seeker.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("Seek decrypted start: %v", err)
	}
	fullGot, err := io.ReadAll(seeker)
	if err != nil || !bytes.Equal(fullGot, plain) {
		t.Fatalf("decrypted full read mismatch: err=%v len=%d", err, len(fullGot))
	}
	_ = decReader.Close()
	if err := store.Delete(ctx, encKey); err != nil {
		t.Fatalf("Delete encrypted: %v", err)
	}
}

func verifyInvalidInputRefusals(t *testing.T, store ports.ObjectStore) {
	t.Helper()
	ctx := context.Background()
	if _, err := store.Put(ctx, "threads/1/nil.bin", "application/octet-stream", 0, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("Put nil body = %v, want ErrInvalidInput", err)
	}
	if _, err := store.PutEncrypted(ctx, "threads/1/nil-enc.bin", 0, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("PutEncrypted nil body = %v, want ErrInvalidInput", err)
	}
	for _, badKey := range []string{"", "/leading/slash", "attachments/../secret", "bad\x00key"} {
		if _, err := store.Put(ctx, badKey, "text/plain", 1, bytes.NewReader([]byte("x"))); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("Put(%q) = %v, want ErrInvalidInput", badKey, err)
		}
		if _, err := store.PutEncrypted(ctx, badKey, 1, bytes.NewReader([]byte("x"))); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("PutEncrypted(%q) = %v, want ErrInvalidInput", badKey, err)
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
		if _, err := store.PresignGet(ctx, badKey, time.Minute); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("PresignGet(%q) = %v, want ErrInvalidInput", badKey, err)
		}
	}
}
