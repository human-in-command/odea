package s3_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/s3"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testpg"
)

func startTestMinIO(t *testing.T) *s3.ObjectStore {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping S3 integration test in -short mode")
	}

	if endpoint := os.Getenv("ODEA_TEST_S3_ENDPOINT"); endpoint != "" {
		accessKey := envOrDefault("ODEA_TEST_S3_ACCESS_KEY", "minioadmin")
		secretKey := envOrDefault("ODEA_TEST_S3_SECRET_KEY", "minioadmin")
		bucket := envOrDefault("ODEA_TEST_S3_BUCKET", "agora-test")
		store, err := s3.NewObjectStore(s3.Config{
			Endpoint:  endpoint,
			AccessKey: accessKey,
			SecretKey: secretKey,
			Bucket:    bucket,
		})
		if err != nil {
			t.Fatalf("NewObjectStore: %v", err)
		}
		t.Cleanup(store.CloseIdleConnections)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := store.EnsureBucket(ctx); err != nil {
			t.Fatalf("EnsureBucket: %v", err)
		}
		return store
	}

	if _, err := exec.LookPath("docker"); err != nil {
		testpg.SkipOrFatal(t, "s3 integration test: ODEA_TEST_S3_ENDPOINT not set and docker not found")
	}
	if err := exec.Command("docker", "info").Run(); err != nil {
		testpg.SkipOrFatal(t, "s3 integration test: docker daemon unavailable: %v", err)
	}

	const (
		rootUser          = "minioadmin"
		rootPass          = "minioadmin123"
		defaultMinIOImage = "cgr.dev/chainguard/minio@sha256:c20251e189233dc49ed79646784d8ffa01ce5571f9a77754d2a53af0447ab904"
	)
	minioImage := strings.TrimSpace(os.Getenv("ODEA_TEST_MINIO_IMAGE"))
	if minioImage == "" {
		minioImage = defaultMinIOImage
	}

	// Capture stdout and stderr separately: on cold CI runners, image-pull progress
	// lands on stderr while the container ID is the last stdout line.
	cmd := exec.Command(
		"docker", "run", "--rm", "-d",
		"-p", "127.0.0.1::9000",
		"--tmpfs", "/data:rw,mode=1777",
		"-e", "MINIO_ROOT_USER="+rootUser,
		"-e", "MINIO_ROOT_PASSWORD="+rootPass,
		minioImage,
		"server", "/data",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		testpg.SkipOrFatal(t, "s3 integration test: failed to start minio container (%s): %v (stderr: %s)", minioImage, err, strings.TrimSpace(stderr.String()))
	}
	containerID := testpg.LastNonEmptyLine(stdout.String())
	if containerID == "" {
		t.Fatalf("docker run produced no minio container ID (stdout: %q, stderr: %q)", stdout.String(), stderr.String())
	}
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "-f", containerID).Run()
	})

	portOut, err := exec.Command("docker", "port", containerID, "9000/tcp").CombinedOutput()
	if err != nil {
		t.Fatalf("docker port failed: %v (%s) (logs: %s)", err, string(portOut), testpg.DockerLogs(containerID))
	}
	endpoint := firstMappedAddr(string(portOut))
	if endpoint == "" {
		t.Fatalf("could not parse docker port output: %q (logs: %s)", string(portOut), testpg.DockerLogs(containerID))
	}

	store, err := s3.NewObjectStore(s3.Config{
		Endpoint:       endpoint,
		AccessKey:      rootUser,
		SecretKey:      rootPass,
		Bucket:         "agora-test",
		RequestTimeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewObjectStore: %v", err)
	}
	t.Cleanup(store.CloseIdleConnections)

	deadline := time.Now().Add(30 * time.Second)
	ready := false
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		err := store.EnsureBucket(ctx)
		cancel()
		if err == nil {
			ready = true
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("minio container did not become ready at %s (logs: %s)", endpoint, testpg.DockerLogs(containerID))
	}
	return store
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func firstMappedAddr(portOutput string) string {
	for _, line := range strings.Split(portOutput, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		host, port, err := net.SplitHostPort(line)
		if err != nil {
			continue
		}
		if host == "0.0.0.0" || host == "::" {
			host = "127.0.0.1"
		}
		return net.JoinHostPort(host, port)
	}
	return ""
}

func TestS3Integration(t *testing.T) {
	store := startTestMinIO(t)
	ctx := context.Background()

	// EnsureBucket must be idempotent.
	if err := store.EnsureBucket(ctx); err != nil {
		t.Fatalf("second EnsureBucket failed: %v", err)
	}

	payload := []byte("hello agora object storage binary payload")
	sumBytes := sha256.Sum256(payload)
	wantSHA := hex.EncodeToString(sumBytes[:])
	key := "attachments/u-1/42/100/" + wantSHA

	// Put.
	meta, err := store.Put(ctx, key, "text/plain; charset=utf-8", int64(len(payload)), bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if meta.Key != key || meta.SizeBytes != int64(len(payload)) || meta.SHA256 != wantSHA || meta.ContentType != "text/plain; charset=utf-8" {
		t.Fatalf("unexpected Put meta: %+v", meta)
	}

	// Head.
	headMeta, err := store.Head(ctx, key)
	if err != nil {
		t.Fatalf("Head: %v", err)
	}
	if headMeta.SizeBytes != int64(len(payload)) || headMeta.ContentType != "text/plain; charset=utf-8" {
		t.Fatalf("unexpected Head meta: %+v", headMeta)
	}

	// Get.
	rc, getMeta, err := store.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer func() { _ = rc.Close() }()

	gotBytes, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read Get body: %v", err)
	}
	if !bytes.Equal(gotBytes, payload) || getMeta.SizeBytes != int64(len(payload)) {
		t.Fatalf("Get mismatch: len=%d meta=%+v", len(gotBytes), getMeta)
	}

	// PresignGet + HTTP fetch with dedicated transport closed after check.
	presignedURL, err := store.PresignGet(ctx, key, 2*time.Minute)
	if err != nil {
		t.Fatalf("PresignGet: %v", err)
	}
	httpTransport := &http.Transport{}
	defer httpTransport.CloseIdleConnections()
	httpClient := &http.Client{Timeout: 5 * time.Second, Transport: httpTransport}

	resp, err := httpClient.Get(presignedURL)
	if err != nil {
		t.Fatalf("HTTP GET presigned URL: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("presigned GET status: got %d, want 200", resp.StatusCode)
	}
	presignedBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read presigned body: %v", err)
	}
	if !bytes.Equal(presignedBody, payload) {
		t.Fatalf("presigned body mismatch: got %q, want %q", presignedBody, payload)
	}

	// Delete + verify ErrNotFound on Head and Get.
	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Head(ctx, key); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Head after Delete: expected ErrNotFound, got %v", err)
	}
	if rc2, _, err := store.Get(ctx, key); !errors.Is(err, domain.ErrNotFound) {
		if rc2 != nil {
			_ = rc2.Close()
		}
		t.Fatalf("Get after Delete: expected ErrNotFound, got %v", err)
	}
	// Idempotent Delete on missing key.
	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("idempotent Delete: %v", err)
	}

	// Encrypted object: PutEncrypted, Head, Get, stream decryption, and PresignGet refusal (#1838).
	ring, err := domain.NewSecretKeyRingFromHex("v1", strings.Repeat("a1", 32))
	if err != nil {
		t.Fatalf("NewSecretKeyRingFromHex: %v", err)
	}
	encKey := "threads/42/encrypted-check.bin"
	encScope := domain.AttachmentStreamScope{ThreadID: 42, ObjectKey: encKey}
	plain := bytes.Repeat([]byte("chunked-s3-encryption-payload-"), 5000)
	encReader, err := domain.NewEncryptedAttachmentReader(ring, encScope, bytes.NewReader(plain))
	if err != nil {
		t.Fatalf("NewEncryptedAttachmentReader: %v", err)
	}
	encMeta, err := store.PutEncrypted(ctx, encKey, domain.EncryptedAttachmentSize(int64(len(plain)), domain.AttachmentChunkPlainSize), encReader)
	if err != nil {
		t.Fatalf("PutEncrypted: %v", err)
	}
	if !encMeta.Encrypted {
		t.Fatal("expected PutEncrypted meta.Encrypted = true")
	}
	if headEnc, err := store.Head(ctx, encKey); err != nil || !headEnc.Encrypted {
		t.Fatalf("Head encrypted = (%+v, %v)", headEnc, err)
	}
	if _, err := store.PresignGet(ctx, encKey, 2*time.Minute); !errors.Is(err, ports.ErrPresignEncrypted) {
		t.Fatalf("PresignGet on encrypted object = %v, want ErrPresignEncrypted", err)
	}
	rawRC, rawMeta, err := store.Get(ctx, encKey)
	if err != nil || !rawMeta.Encrypted {
		t.Fatalf("Get encrypted = (%+v, %v)", rawMeta, err)
	}
	decRC, err := domain.OpenEncryptedAttachmentStream(ring, "v1", encScope, int64(len(plain)), rawMeta.SizeBytes, rawRC)
	if err != nil {
		_ = rawRC.Close()
		t.Fatalf("OpenEncryptedAttachmentStream: %v", err)
	}
	defer func() { _ = decRC.Close() }()
	rs := decRC.(io.ReadSeeker)
	if _, err := rs.Seek(50000, io.SeekStart); err != nil {
		t.Fatalf("Seek range: %v", err)
	}
	rangeGot := make([]byte, 128)
	if _, err := io.ReadFull(rs, rangeGot); err != nil {
		t.Fatalf("ReadFull range: %v", err)
	}
	if !bytes.Equal(rangeGot, plain[50000:50128]) {
		t.Fatal("S3 encrypted range read mismatch")
	}
	if _, err := rs.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("Seek start: %v", err)
	}
	fullGot, err := io.ReadAll(rs)
	if err != nil {
		t.Fatalf("ReadAll decrypted S3 object: %v", err)
	}
	if !bytes.Equal(fullGot, plain) {
		t.Fatal("S3 encrypted full read mismatch")
	}
	if err := store.Delete(ctx, encKey); err != nil {
		t.Fatalf("Delete encrypted: %v", err)
	}
}
