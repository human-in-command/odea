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

func RunObjectStoreContract(tst *testing.T, newStore func(*testing.T) ports.ObjectStore, opts ObjectStoreContractOptions) {
	tst.Helper()

	tst.Run("plain lifecycle", func(sub *testing.T) {
		store := newStore(sub)
		verifyPlainLifecycle(sub, store, opts)
	})

	tst.Run("overwrite and defaults", func(sub *testing.T) {
		store := newStore(sub)
		verifyOverwriteAndDefaults(sub, store)
	})

	tst.Run("encrypted lifecycle", func(sub *testing.T) {
		store := newStore(sub)
		verifyEncryptedLifecycle(sub, store)
	})

	tst.Run("invalid input refusals", func(sub *testing.T) {
		store := newStore(sub)
		verifyInvalidInputRefusals(sub, store)
	})
}

func verifyPlainLifecycle(tst *testing.T, store ports.ObjectStore, opts ObjectStoreContractOptions) {
	tst.Helper()
	ctx := context.Background()
	payload := []byte("hello odea shared objectstore contract payload")
	sumBytes := sha256.Sum256(payload)
	wantSHA := hex.EncodeToString(sumBytes[:])
	key := "threads/42/contract-" + wantSHA[:16] + ".txt"

	meta, err := store.Put(ctx, key, "text/plain; charset=utf-8", int64(len(payload)), bytes.NewReader(payload))
	if err != nil {
		tst.Fatalf("Put: %v", err)
	}
	if meta.Key != key || meta.SizeBytes != int64(len(payload)) || meta.SHA256 != wantSHA || meta.ContentType != "text/plain; charset=utf-8" || meta.Encrypted {
		tst.Fatalf("unexpected Put meta: %+v", meta)
	}

	headMeta, err := store.Head(ctx, key)
	if err != nil {
		tst.Fatalf("Head: %v", err)
	}
	if headMeta.SizeBytes != int64(len(payload)) || headMeta.ContentType != "text/plain; charset=utf-8" || headMeta.Encrypted {
		tst.Fatalf("unexpected Head meta: %+v", headMeta)
	}
	if headMeta.SHA256 != "" && headMeta.SHA256 != wantSHA {
		tst.Fatalf("Head SHA256 = %q, want %q", headMeta.SHA256, wantSHA)
	}

	reader, getMeta, err := store.Get(ctx, key)
	if err != nil {
		tst.Fatalf("Get: %v", err)
	}
	seeker, ok := reader.(io.ReadSeeker)
	if !ok {
		_ = reader.Close()
		tst.Fatal("expected Get reader to implement io.ReadSeeker")
	}
	if _, err := seeker.Seek(6, io.SeekStart); err != nil {
		_ = reader.Close()
		tst.Fatalf("Seek middle: %v", err)
	}
	sliceBuf := make([]byte, 4)
	if _, err := io.ReadFull(seeker, sliceBuf); err != nil {
		_ = reader.Close()
		tst.Fatalf("ReadFull middle: %v", err)
	}
	if string(sliceBuf) != "odea" {
		_ = reader.Close()
		tst.Fatalf("range read = %q, want odea", string(sliceBuf))
	}
	if _, err := seeker.Seek(0, io.SeekStart); err != nil {
		_ = reader.Close()
		tst.Fatalf("Seek start: %v", err)
	}
	gotBytes, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil {
		tst.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(gotBytes, payload) || getMeta.SizeBytes != int64(len(payload)) || getMeta.Encrypted {
		tst.Fatalf("Get mismatch: len=%d meta=%+v", len(gotBytes), getMeta)
	}

	verifyPlainPresign(tst, ctx, store, key, payload, opts.PresignSupported)

	if err := store.Delete(ctx, key); err != nil {
		tst.Fatalf("Delete: %v", err)
	}
	if _, err := store.Head(ctx, key); !errors.Is(err, domain.ErrNotFound) {
		tst.Fatalf("Head after Delete = %v, want ErrNotFound", err)
	}
	if missingReader, _, err := store.Get(ctx, key); !errors.Is(err, domain.ErrNotFound) {
		if missingReader != nil {
			_ = missingReader.Close()
		}
		tst.Fatalf("Get after Delete = %v, want ErrNotFound", err)
	}
	if err := store.Delete(ctx, key); err != nil {
		tst.Fatalf("idempotent Delete: %v", err)
	}
}

func verifyPlainPresign(tst *testing.T, ctx context.Context, store ports.ObjectStore, key string, payload []byte, supported bool) {
	tst.Helper()
	presignedURL, err := store.PresignGet(ctx, key, 2*time.Minute)
	if !supported {
		if !errors.Is(err, ports.ErrUnsupported) {
			tst.Fatalf("PresignGet plain = %v, want ErrUnsupported", err)
		}
		return
	}
	if err != nil {
		tst.Fatalf("PresignGet plain: %v", err)
	}
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	client := &http.Client{Timeout: 5 * time.Second, Transport: transport}
	resp, err := client.Get(presignedURL)
	if err != nil {
		tst.Fatalf("HTTP GET presigned URL: %v", err)
	}
	body, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || readErr != nil || !bytes.Equal(body, payload) {
		tst.Fatalf("presigned GET mismatch: status=%d err=%v len=%d", resp.StatusCode, readErr, len(body))
	}
}

func verifyOverwriteAndDefaults(tst *testing.T, store ports.ObjectStore) {
	tst.Helper()
	ctx := context.Background()
	key := "threads/7/overwrite.bin"
	firstMeta, err := store.Put(ctx, key, "", 5, bytes.NewReader([]byte("first")))
	if err != nil {
		tst.Fatalf("Put first: %v", err)
	}
	if firstMeta.ContentType != "application/octet-stream" || firstMeta.SizeBytes != 5 {
		tst.Fatalf("unexpected default meta: %+v", firstMeta)
	}

	secondPayload := []byte("second-longer-payload")
	secondMeta, err := store.Put(ctx, key, "application/pdf", int64(len(secondPayload)), bytes.NewReader(secondPayload))
	if err != nil {
		tst.Fatalf("Put second: %v", err)
	}
	if secondMeta.ContentType != "application/pdf" || secondMeta.SizeBytes != int64(len(secondPayload)) {
		tst.Fatalf("unexpected overwritten meta: %+v", secondMeta)
	}
	reader, getMeta, err := store.Get(ctx, key)
	if err != nil {
		tst.Fatalf("Get overwritten: %v", err)
	}
	got, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil || !bytes.Equal(got, secondPayload) || getMeta.ContentType != "application/pdf" {
		tst.Fatalf("overwritten Get mismatch: got=%q meta=%+v err=%v", string(got), getMeta, err)
	}
	if err := store.Delete(ctx, key); err != nil {
		tst.Fatalf("Delete overwritten: %v", err)
	}
}

func verifyEncryptedLifecycle(tst *testing.T, store ports.ObjectStore) {
	tst.Helper()
	ctx := context.Background()
	ring, err := domain.NewSecretKeyRingFromHex("v1", strings.Repeat("a1", 32))
	if err != nil {
		tst.Fatalf("NewSecretKeyRingFromHex: %v", err)
	}
	encKey := "threads/42/encrypted-contract.bin"
	encScope := domain.AttachmentStreamScope{ThreadID: 42, ObjectKey: encKey}
	plain := bytes.Repeat([]byte("chunked-contract-encryption-"), 4000)
	encReader, err := domain.NewEncryptedAttachmentReader(ring, encScope, bytes.NewReader(plain))
	if err != nil {
		tst.Fatalf("NewEncryptedAttachmentReader: %v", err)
	}
	encSize := domain.EncryptedAttachmentSize(int64(len(plain)), domain.AttachmentChunkPlainSize)
	encMeta, err := store.PutEncrypted(ctx, encKey, encSize, encReader)
	if err != nil {
		tst.Fatalf("PutEncrypted: %v", err)
	}
	if !encMeta.Encrypted || encMeta.SizeBytes != encSize {
		tst.Fatalf("unexpected encrypted meta: %+v", encMeta)
	}
	headMeta, err := store.Head(ctx, encKey)
	if err != nil || !headMeta.Encrypted || headMeta.SizeBytes != encSize {
		tst.Fatalf("Head encrypted = (%+v, %v)", headMeta, err)
	}
	if _, err := store.PresignGet(ctx, encKey, 2*time.Minute); !errors.Is(err, ports.ErrPresignEncrypted) || !errors.Is(err, domain.ErrConflict) {
		tst.Fatalf("PresignGet encrypted = %v, want ErrPresignEncrypted / ErrConflict", err)
	}
	rawReader, rawMeta, err := store.Get(ctx, encKey)
	if err != nil || !rawMeta.Encrypted {
		if rawReader != nil {
			_ = rawReader.Close()
		}
		tst.Fatalf("Get encrypted = (%+v, %v)", rawMeta, err)
	}
	decReader, err := domain.OpenEncryptedAttachmentStream(ring, "v1", encScope, int64(len(plain)), rawMeta.SizeBytes, rawReader)
	if err != nil {
		_ = rawReader.Close()
		tst.Fatalf("OpenEncryptedAttachmentStream: %v", err)
	}
	defer func() { _ = decReader.Close() }()

	seeker, ok := decReader.(io.ReadSeeker)
	if !ok {
		tst.Fatal("expected decrypted reader to implement io.ReadSeeker")
	}
	if _, err := seeker.Seek(40000, io.SeekStart); err != nil {
		tst.Fatalf("Seek decrypted range: %v", err)
	}
	rangeBuf := make([]byte, 128)
	if _, err := io.ReadFull(seeker, rangeBuf); err != nil {
		tst.Fatalf("ReadFull decrypted range: %v", err)
	}
	if !bytes.Equal(rangeBuf, plain[40000:40128]) {
		tst.Fatal("decrypted range read mismatch")
	}
	if _, err := seeker.Seek(0, io.SeekStart); err != nil {
		tst.Fatalf("Seek decrypted start: %v", err)
	}
	fullGot, err := io.ReadAll(seeker)
	if err != nil || !bytes.Equal(fullGot, plain) {
		tst.Fatalf("decrypted full read mismatch: err=%v len=%d", err, len(fullGot))
	}
	_ = decReader.Close()
	if err := store.Delete(ctx, encKey); err != nil {
		tst.Fatalf("Delete encrypted: %v", err)
	}
}

func verifyInvalidInputRefusals(tst *testing.T, store ports.ObjectStore) {
	tst.Helper()
	ctx := context.Background()
	if _, err := store.Put(ctx, "threads/1/nil.bin", "application/octet-stream", 0, nil); !errors.Is(err, domain.ErrInvalidInput) {
		tst.Fatalf("Put nil body = %v, want ErrInvalidInput", err)
	}
	if _, err := store.PutEncrypted(ctx, "threads/1/nil-enc.bin", 0, nil); !errors.Is(err, domain.ErrInvalidInput) {
		tst.Fatalf("PutEncrypted nil body = %v, want ErrInvalidInput", err)
	}
	for _, badKey := range []string{"", "/leading/slash", "attachments/../secret", "bad\x00key"} {
		if _, err := store.Put(ctx, badKey, "text/plain", 1, bytes.NewReader([]byte("x"))); !errors.Is(err, domain.ErrInvalidInput) {
			tst.Errorf("Put(%q) = %v, want ErrInvalidInput", badKey, err)
		}
		if _, err := store.PutEncrypted(ctx, badKey, 1, bytes.NewReader([]byte("x"))); !errors.Is(err, domain.ErrInvalidInput) {
			tst.Errorf("PutEncrypted(%q) = %v, want ErrInvalidInput", badKey, err)
		}
		if reader, _, err := store.Get(ctx, badKey); !errors.Is(err, domain.ErrInvalidInput) {
			if reader != nil {
				_ = reader.Close()
			}
			tst.Errorf("Get(%q) = %v, want ErrInvalidInput", badKey, err)
		}
		if _, err := store.Head(ctx, badKey); !errors.Is(err, domain.ErrInvalidInput) {
			tst.Errorf("Head(%q) = %v, want ErrInvalidInput", badKey, err)
		}
		if err := store.Delete(ctx, badKey); !errors.Is(err, domain.ErrInvalidInput) {
			tst.Errorf("Delete(%q) = %v, want ErrInvalidInput", badKey, err)
		}
		if _, err := store.PresignGet(ctx, badKey, time.Minute); !errors.Is(err, domain.ErrInvalidInput) {
			tst.Errorf("PresignGet(%q) = %v, want ErrInvalidInput", badKey, err)
		}
	}
}
