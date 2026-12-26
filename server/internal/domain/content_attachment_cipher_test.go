package domain

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"io"
	"runtime"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestAttachmentStreamRoundTripVariousSizes(t *testing.T) {
	t.Parallel()
	ring := testKeyRing(t, "v1", testKeyA, "")
	scope := AttachmentStreamScope{ThreadID: 42, ObjectKey: "threads/42/abc.bin"}

	const chunkSize = 64
	sizes := []int{0, 1, 17, 63, 64, 65, 127, 128, 129, 255}
	for _, sz := range sizes {
		plain := make([]byte, sz)
		if _, err := io.ReadFull(rand.Reader, plain); err != nil {
			t.Fatalf("rand: %v", err)
		}
		encR, err := newEncryptedAttachmentReaderWithChunkSize(ring, scope, bytes.NewReader(plain), chunkSize)
		if err != nil {
			t.Fatalf("size %d encrypt init: %v", sz, err)
		}
		cipherBytes, err := io.ReadAll(encR)
		if err != nil {
			t.Fatalf("size %d encrypt read: %v", sz, err)
		}
		if got, want := int64(len(cipherBytes)), EncryptedAttachmentSize(int64(sz), chunkSize); got != want {
			t.Fatalf("size %d cipher len = %d, want %d", sz, got, want)
		}
		if sz >= 16 && bytes.Contains(cipherBytes, plain) {
			t.Fatalf("size %d ciphertext contains plaintext", sz)
		}

		decR, err := NewDecryptedAttachmentReader(ring, "v1", scope, bytes.NewReader(cipherBytes))
		if err != nil {
			t.Fatalf("size %d decrypt init: %v", sz, err)
		}
		gotPlain, err := io.ReadAll(decR)
		if err != nil {
			t.Fatalf("size %d decrypt read: %v", sz, err)
		}
		if !bytes.Equal(gotPlain, plain) {
			t.Fatalf("size %d plaintext mismatch", sz)
		}
	}
}

func TestAttachmentStreamRejectsTruncationReorderingTamperingAndCopy(t *testing.T) {
	t.Parallel()
	ring := testKeyRing(t, "v1", testKeyA, "")
	scope := AttachmentStreamScope{ThreadID: 10, ObjectKey: "threads/10/obj1.bin"}
	const chunkSize = 64

	plain := bytes.Repeat([]byte("0123456789abcdef"), 12)
	encR, err := newEncryptedAttachmentReaderWithChunkSize(ring, scope, bytes.NewReader(plain), chunkSize)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	cipherBytes, err := io.ReadAll(encR)
	if err != nil {
		t.Fatalf("encrypt read: %v", err)
	}

	encChunkLen := attachmentChunkOverhead + chunkSize

	t.Run("truncated_header", func(t *testing.T) {
		r, _ := NewDecryptedAttachmentReader(ring, "v1", scope, bytes.NewReader(cipherBytes[:6]))
		if _, err := io.ReadAll(r); err == nil {
			t.Fatal("expected error for truncated header")
		}
	})

	t.Run("header_only", func(t *testing.T) {
		r, _ := NewDecryptedAttachmentReader(ring, "v1", scope, bytes.NewReader(cipherBytes[:attachmentStreamHeaderSize]))
		if _, err := io.ReadAll(r); err == nil {
			t.Fatal("expected error for header-only stream")
		}
	})

	t.Run("truncated_mid_chunk", func(t *testing.T) {
		r, _ := NewDecryptedAttachmentReader(ring, "v1", scope, bytes.NewReader(cipherBytes[:len(cipherBytes)-10]))
		if _, err := io.ReadAll(r); err == nil {
			t.Fatal("expected error for mid-chunk truncation")
		}
	})

	t.Run("truncated_exact_chunk_boundary_refused_before_serving", func(t *testing.T) {
		cut := cipherBytes[:attachmentStreamHeaderSize+encChunkLen]
		r, _ := NewDecryptedAttachmentReader(ring, "v1", scope, bytes.NewReader(cut))
		buf := make([]byte, 32)
		n, err := r.Read(buf)
		if err == nil || n != 0 {
			t.Fatalf("expected immediate refusal on chunk-boundary truncation, got n=%d err=%v", n, err)
		}
	})

	t.Run("reordered_chunks", func(t *testing.T) {
		swapped := append([]byte(nil), cipherBytes...)
		c0Start := attachmentStreamHeaderSize
		c1Start := c0Start + encChunkLen
		c0 := append([]byte(nil), swapped[c0Start:c1Start]...)
		copy(swapped[c0Start:c1Start], swapped[c1Start:c1Start+encChunkLen])
		copy(swapped[c1Start:c1Start+encChunkLen], c0)
		r, _ := NewDecryptedAttachmentReader(ring, "v1", scope, bytes.NewReader(swapped))
		if _, err := io.ReadAll(r); err == nil {
			t.Fatal("expected error for reordered chunks")
		}
	})

	t.Run("duplicated_chunk", func(t *testing.T) {
		dup := append([]byte(nil), cipherBytes[:attachmentStreamHeaderSize+encChunkLen]...)
		dup = append(dup, cipherBytes[attachmentStreamHeaderSize:attachmentStreamHeaderSize+encChunkLen]...)
		r, _ := NewDecryptedAttachmentReader(ring, "v1", scope, bytes.NewReader(dup))
		if _, err := io.ReadAll(r); err == nil {
			t.Fatal("expected error for duplicated chunk")
		}
	})

	t.Run("copied_to_different_object_key", func(t *testing.T) {
		otherKey := AttachmentStreamScope{ThreadID: 10, ObjectKey: "threads/10/obj2.bin"}
		r, _ := NewDecryptedAttachmentReader(ring, "v1", otherKey, bytes.NewReader(cipherBytes))
		if _, err := io.ReadAll(r); err == nil {
			t.Fatal("expected error for copied object key")
		}
	})

	t.Run("copied_to_different_thread", func(t *testing.T) {
		otherThread := AttachmentStreamScope{ThreadID: 11, ObjectKey: "threads/10/obj1.bin"}
		r, _ := NewDecryptedAttachmentReader(ring, "v1", otherThread, bytes.NewReader(cipherBytes))
		if _, err := io.ReadAll(r); err == nil {
			t.Fatal("expected error for copied thread")
		}
	})

	t.Run("tampered_ciphertext_byte", func(t *testing.T) {
		tampered := append([]byte(nil), cipherBytes...)
		tampered[attachmentStreamHeaderSize+SecretNonceSizeBytes+5] ^= 0xff
		r, _ := NewDecryptedAttachmentReader(ring, "v1", scope, bytes.NewReader(tampered))
		if _, err := io.ReadAll(r); err == nil {
			t.Fatal("expected error for tampered ciphertext")
		}
	})

	t.Run("tampered_header_chunk_size", func(t *testing.T) {
		tampered := append([]byte(nil), cipherBytes...)
		binary.BigEndian.PutUint32(tampered[8:12], 32)
		r, _ := NewDecryptedAttachmentReader(ring, "v1", scope, bytes.NewReader(tampered))
		if _, err := io.ReadAll(r); err == nil {
			t.Fatal("expected error for tampered header chunk size")
		}
	})
}

type readSeekCloser struct {
	*bytes.Reader
}

func (readSeekCloser) Close() error { return nil }

func TestOpenEncryptedAttachmentStreamSeekAndTruncation(t *testing.T) {
	t.Parallel()
	ring := testKeyRing(t, "v1", testKeyA, "")
	scope := AttachmentStreamScope{ThreadID: 7, ObjectKey: "threads/7/video.mp4"}
	plain := make([]byte, AttachmentChunkPlainSize*2+1234)
	for i := range plain {
		plain[i] = byte((i * 31) ^ (i >> 8))
	}
	encR, err := NewEncryptedAttachmentReader(ring, scope, bytes.NewReader(plain))
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	cipherBytes, err := io.ReadAll(encR)
	if err != nil {
		t.Fatalf("read cipher: %v", err)
	}

	rc, err := OpenEncryptedAttachmentStream(ring, "v1", scope, int64(len(plain)), int64(len(cipherBytes)), readSeekCloser{bytes.NewReader(cipherBytes)})
	if err != nil {
		t.Fatalf("OpenEncryptedAttachmentStream: %v", err)
	}
	defer func() { _ = rc.Close() }()

	rs := rc.(io.ReadSeeker)
	endPos, err := rs.Seek(0, io.SeekEnd)
	if err != nil || endPos != int64(len(plain)) {
		t.Fatalf("SeekEnd = (%d, %v), want %d", endPos, err, len(plain))
	}

	// Range read spanning across chunk 0 -> chunk 1 boundary and into chunk 2 (#1838).
	start := int64(AttachmentChunkPlainSize - 100)
	if _, err := rs.Seek(start, io.SeekStart); err != nil {
		t.Fatalf("Seek(%d): %v", start, err)
	}
	part := make([]byte, AttachmentChunkPlainSize+500)
	if _, err := io.ReadFull(rs, part); err != nil {
		t.Fatalf("ReadFull range: %v", err)
	}
	if !bytes.Equal(part, plain[start:start+int64(len(part))]) {
		t.Fatal("range read mismatch across chunk boundaries")
	}

	// Truncated stored size must be refused immediately on open (#1838).
	if bad, err := OpenEncryptedAttachmentStream(ring, "v1", scope, int64(len(plain)), int64(len(cipherBytes)-1), readSeekCloser{bytes.NewReader(cipherBytes[:len(cipherBytes)-1])}); err == nil {
		_ = bad.Close()
		t.Fatal("expected size mismatch error on truncated object")
	}
}

func TestAttachmentStreamMaxSizeBoundedMemory(t *testing.T) {
	ring := testKeyRing(t, "v1", testKeyA, "")
	scope := AttachmentStreamScope{ThreadID: 99, ObjectKey: "threads/99/max.bin"}
	const total = apiv3.AttachmentMaxBytes

	src := &patternReader{remaining: total}
	encR, err := NewEncryptedAttachmentReader(ring, scope, src)
	if err != nil {
		t.Fatalf("NewEncryptedAttachmentReader: %v", err)
	}
	decR, err := NewDecryptedAttachmentReader(ring, "v1", scope, encR)
	if err != nil {
		t.Fatalf("NewDecryptedAttachmentReader: %v", err)
	}

	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	buf := make([]byte, 32*1024)
	var readTotal int64
	var expectIdx int64
	for {
		n, rerr := decR.Read(buf)
		for i := 0; i < n; i++ {
			if buf[i] != byte(expectIdx) {
				t.Fatalf("byte %d mismatch: got %d, want %d", expectIdx, buf[i], byte(expectIdx))
			}
			expectIdx++
		}
		readTotal += int64(n)
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			t.Fatalf("stream round-trip read: %v", rerr)
		}
	}
	if readTotal != total {
		t.Fatalf("round-trip read %d bytes, want %d", readTotal, total)
	}

	runtime.GC()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	// HeapInuse growth must stay tiny (well under 16 MiB) for a 100 MiB file (#1838).
	if after.HeapInuse > before.HeapInuse+16*1024*1024 {
		t.Fatalf("excessive heap growth during 100 MiB stream: before=%d after=%d", before.HeapInuse, after.HeapInuse)
	}
}

type patternReader struct {
	remaining int64
	offset    int64
}

func (p *patternReader) Read(b []byte) (int, error) {
	if p.remaining <= 0 {
		return 0, io.EOF
	}
	n := len(b)
	if int64(n) > p.remaining {
		n = int(p.remaining)
	}
	for i := 0; i < n; i++ {
		b[i] = byte(p.offset)
		p.offset++
	}
	p.remaining -= int64(n)
	return n, nil
}

func TestAttachmentNameEncryptDecrypt(t *testing.T) {
	t.Parallel()
	ring := testKeyRing(t, "v1", testKeyA, "")

	plain, keyOff, err := EncryptAttachmentName(ContentEncryptionOff, ring, 5, "report.pdf")
	if err != nil || keyOff != nil || plain != "report.pdf" {
		t.Fatalf("off mode = (%q, %v, %v)", plain, keyOff, err)
	}
	got, err := DecryptAttachmentName(ring, 5, keyOff, plain)
	if err != nil || got != "report.pdf" {
		t.Fatalf("decrypt off = (%q, %v)", got, err)
	}

	sealed, keyOn, err := EncryptAttachmentName(ContentEncryptionOn, ring, 5, "secret-plan.pdf")
	if err != nil || keyOn == nil || *keyOn != "v1" || strings.Contains(sealed, "secret-plan") {
		t.Fatalf("on mode = (%q, %v, %v)", sealed, keyOn, err)
	}
	gotOn, err := DecryptAttachmentName(ring, 5, keyOn, sealed)
	if err != nil || gotOn != "secret-plan.pdf" {
		t.Fatalf("decrypt on = (%q, %v)", gotOn, err)
	}
	if _, err := DecryptAttachmentName(ring, 6, keyOn, sealed); err == nil {
		t.Fatal("expected error decrypting attachment name under wrong thread scope")
	}
}
