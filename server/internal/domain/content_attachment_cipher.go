package domain

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	AttachmentChunkPlainSize    = 64 * 1024
	maxAttachmentChunkPlainSize = 1 << 20
	attachmentStreamMagic       = "ODEAATT1"
	attachmentStreamHeaderSize  = 12
	attachmentChunkTagSize      = 16
	attachmentChunkOverhead     = SecretNonceSizeBytes + attachmentChunkTagSize
)

type AttachmentStreamScope struct {
	ThreadID  int64
	ObjectKey string
}

func (s AttachmentStreamScope) validate() error {
	if s.ThreadID <= 0 {
		return fmt.Errorf("attachment stream thread id must be positive, got %d: %w", s.ThreadID, ErrInvalidInput)
	}
	if strings.TrimSpace(s.ObjectKey) == "" {
		return fmt.Errorf("attachment stream object key is required: %w", ErrInvalidInput)
	}
	return nil
}

func AttachmentNameScope(threadID int64) ContentScope {
	return ThreadContentScope("attachments", "name", threadID)
}

func EncryptAttachmentName(mode ContentEncryptionMode, ring SecretKeyRing, threadID int64, plaintext string) (string, *string, error) {
	return WriteStoredContent(mode, ring, AttachmentNameScope(threadID), plaintext)
}

func DecryptAttachmentName(ring SecretKeyRing, threadID int64, keyID *string, stored string) (string, error) {
	return ReadStoredContent(ring, AttachmentNameScope(threadID), keyID, stored)
}

// AttachmentChunkAAD binds each chunk to its thread, object key, chunk size, index, and finality (#1838).
func AttachmentChunkAAD(scope AttachmentStreamScope, chunkSize uint32, chunkIndex uint64, final bool) ([]byte, error) {
	if err := scope.validate(); err != nil {
		return nil, err
	}
	if chunkSize == 0 || chunkSize > maxAttachmentChunkPlainSize {
		return nil, fmt.Errorf("invalid attachment chunk size %d: %w", chunkSize, ErrInvalidInput)
	}
	const prefix = "odea:att:v1:"
	aad := make([]byte, len(prefix)+8+4+len(scope.ObjectKey)+4+8+1)
	off := copy(aad, prefix)
	binary.BigEndian.PutUint64(aad[off:off+8], uint64(scope.ThreadID))
	off += 8
	binary.BigEndian.PutUint32(aad[off:off+4], uint32(len(scope.ObjectKey)))
	off += 4
	off += copy(aad[off:], scope.ObjectKey)
	binary.BigEndian.PutUint32(aad[off:off+4], chunkSize)
	off += 4
	binary.BigEndian.PutUint64(aad[off:off+8], chunkIndex)
	off += 8
	if final {
		aad[off] = 1
	}
	return aad, nil
}

func EncryptedAttachmentSize(plainSize int64, chunkPlainSize int) int64 {
	if plainSize < 0 || chunkPlainSize <= 0 {
		return -1
	}
	if plainSize == 0 {
		return int64(attachmentStreamHeaderSize + attachmentChunkOverhead)
	}
	c := int64(chunkPlainSize)
	chunks := (plainSize + c - 1) / c
	return int64(attachmentStreamHeaderSize) + plainSize + chunks*int64(attachmentChunkOverhead)
}

func newAttachmentGCM(ring SecretKeyRing, keyID string) (cipher.AEAD, error) {
	key, ok := ring.Keys[keyID]
	if !ok || len(key) != SecretKeySizeBytes {
		return nil, fmt.Errorf("unknown secret key id %q", keyID)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("init aes cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("init aes-gcm: %w", err)
	}
	return gcm, nil
}

func NewEncryptedAttachmentReader(ring SecretKeyRing, scope AttachmentStreamScope, src io.Reader) (io.Reader, error) {
	return newEncryptedAttachmentReaderWithChunkSize(ring, scope, src, AttachmentChunkPlainSize)
}

func newEncryptedAttachmentReaderWithChunkSize(ring SecretKeyRing, scope AttachmentStreamScope, src io.Reader, chunkSize int) (io.Reader, error) {
	if err := scope.validate(); err != nil {
		return nil, err
	}
	if src == nil {
		return nil, fmt.Errorf("attachment encryption source reader is nil: %w", ErrInvalidInput)
	}
	if chunkSize <= 0 || chunkSize > maxAttachmentChunkPlainSize {
		return nil, fmt.Errorf("invalid attachment chunk size %d: %w", chunkSize, ErrInvalidInput)
	}
	gcm, err := newAttachmentGCM(ring, ring.ActiveKeyID)
	if err != nil {
		return nil, err
	}
	var hdr [attachmentStreamHeaderSize]byte
	copy(hdr[:8], attachmentStreamMagic)
	binary.BigEndian.PutUint32(hdr[8:12], uint32(chunkSize))
	r := &encryptedAttachmentReader{
		src:       src,
		gcm:       gcm,
		scope:     scope,
		chunkSize: chunkSize,
		header:    hdr,
		plainBuf:  make([]byte, chunkSize+1),
		encBuf:    make([]byte, 0, attachmentChunkOverhead+chunkSize),
	}
	r.out = r.header[:]
	return r, nil
}

type encryptedAttachmentReader struct {
	src       io.Reader
	gcm       cipher.AEAD
	scope     AttachmentStreamScope
	chunkSize int
	header    [attachmentStreamHeaderSize]byte
	plainBuf  []byte
	encBuf    []byte
	out       []byte
	chunkIdx  uint64
	peekByte  byte
	hasPeek   bool
	eof       bool
}

func (r *encryptedAttachmentReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for len(r.out) == 0 {
		if r.eof {
			return 0, io.EOF
		}
		if err := r.fillNextChunk(); err != nil {
			return 0, err
		}
	}
	n := copy(p, r.out)
	r.out = r.out[n:]
	return n, nil
}

func (r *encryptedAttachmentReader) fillNextChunk() error {
	off := 0
	if r.hasPeek {
		r.plainBuf[0] = r.peekByte
		r.hasPeek = false
		off = 1
	}
	n, err := io.ReadFull(r.src, r.plainBuf[off:])
	total := off + n
	var plain []byte
	isFinal := false
	switch {
	case err == nil:
		r.peekByte = r.plainBuf[r.chunkSize]
		r.hasPeek = true
		plain = r.plainBuf[:r.chunkSize]
	case errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF):
		r.eof = true
		isFinal = true
		plain = r.plainBuf[:total]
	default:
		return err
	}
	aad, err := AttachmentChunkAAD(r.scope, uint32(r.chunkSize), r.chunkIdx, isFinal)
	if err != nil {
		return err
	}
	r.encBuf = r.encBuf[:SecretNonceSizeBytes]
	if _, err := io.ReadFull(rand.Reader, r.encBuf); err != nil {
		return fmt.Errorf("generate attachment chunk nonce: %w", err)
	}
	r.encBuf = r.gcm.Seal(r.encBuf, r.encBuf, plain, aad)
	r.out = r.encBuf
	r.chunkIdx++
	return nil
}

func parseAttachmentStreamHeader(src io.Reader) (int, error) {
	var hdr [attachmentStreamHeaderSize]byte
	if _, err := io.ReadFull(src, hdr[:]); err != nil {
		return 0, fmt.Errorf("read encrypted attachment header: %w", err)
	}
	if string(hdr[:8]) != attachmentStreamMagic {
		return 0, errors.New("invalid encrypted attachment header magic")
	}
	chunkSize := int(binary.BigEndian.Uint32(hdr[8:12]))
	if chunkSize <= 0 || chunkSize > maxAttachmentChunkPlainSize {
		return 0, fmt.Errorf("invalid encrypted attachment chunk size %d", chunkSize)
	}
	return chunkSize, nil
}

func NewDecryptedAttachmentReader(ring SecretKeyRing, keyID string, scope AttachmentStreamScope, src io.Reader) (io.Reader, error) {
	if err := scope.validate(); err != nil {
		return nil, err
	}
	if src == nil {
		return nil, fmt.Errorf("attachment decryption source reader is nil: %w", ErrInvalidInput)
	}
	gcm, err := newAttachmentGCM(ring, keyID)
	if err != nil {
		return nil, err
	}
	return &decryptedAttachmentReader{
		src:   src,
		gcm:   gcm,
		scope: scope,
	}, nil
}

type decryptedAttachmentReader struct {
	src        io.Reader
	gcm        cipher.AEAD
	scope      AttachmentStreamScope
	chunkSize  int
	headerRead bool
	encBuf     []byte
	plainBuf   []byte
	out        []byte
	chunkIdx   uint64
	peekByte   byte
	hasPeek    bool
	eof        bool
}

func (r *decryptedAttachmentReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for len(r.out) == 0 {
		if r.eof {
			return 0, io.EOF
		}
		if !r.headerRead {
			cs, err := parseAttachmentStreamHeader(r.src)
			if err != nil {
				return 0, err
			}
			r.chunkSize = cs
			r.headerRead = true
			r.encBuf = make([]byte, attachmentChunkOverhead+cs+1)
			r.plainBuf = make([]byte, 0, cs)
		}
		if err := r.fillNextChunk(); err != nil {
			return 0, err
		}
	}
	n := copy(p, r.out)
	r.out = r.out[n:]
	return n, nil
}

func (r *decryptedAttachmentReader) fillNextChunk() error {
	off := 0
	if r.hasPeek {
		r.encBuf[0] = r.peekByte
		r.hasPeek = false
		off = 1
	}
	n, err := io.ReadFull(r.src, r.encBuf[off:])
	total := off + n
	fullEncChunk := attachmentChunkOverhead + r.chunkSize
	var enc []byte
	isFinal := false
	switch {
	case err == nil:
		r.peekByte = r.encBuf[fullEncChunk]
		r.hasPeek = true
		enc = r.encBuf[:fullEncChunk]
	case errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF):
		r.eof = true
		isFinal = true
		enc = r.encBuf[:total]
	default:
		return err
	}
	if len(enc) < attachmentChunkOverhead {
		return errors.New("truncated encrypted attachment chunk")
	}
	aad, err := AttachmentChunkAAD(r.scope, uint32(r.chunkSize), r.chunkIdx, isFinal)
	if err != nil {
		return err
	}
	plain, err := r.gcm.Open(r.plainBuf[:0], enc[:SecretNonceSizeBytes], enc[SecretNonceSizeBytes:], aad)
	if err != nil {
		return fmt.Errorf("decrypt attachment chunk %d: %w", r.chunkIdx, err)
	}
	r.plainBuf = plain
	r.out = plain
	r.chunkIdx++
	return nil
}

// OpenEncryptedAttachmentStream opens a decrypting stream over src, returning an
// io.ReadSeekCloser when src implements io.ReadSeeker so HTTP Range requests work (#1838).
func OpenEncryptedAttachmentStream(
	ring SecretKeyRing,
	keyID string,
	scope AttachmentStreamScope,
	plainSize, storedSize int64,
	src io.ReadCloser,
) (io.ReadCloser, error) {
	if err := scope.validate(); err != nil {
		return nil, err
	}
	if src == nil {
		return nil, fmt.Errorf("attachment decryption source is nil: %w", ErrInvalidInput)
	}
	if plainSize < 0 {
		return nil, fmt.Errorf("attachment plain size must be non-negative: %w", ErrInvalidInput)
	}
	gcm, err := newAttachmentGCM(ring, keyID)
	if err != nil {
		return nil, err
	}
	chunkSize, err := parseAttachmentStreamHeader(src)
	if err != nil {
		return nil, err
	}
	wantStored := EncryptedAttachmentSize(plainSize, chunkSize)
	if storedSize >= 0 && storedSize != wantStored {
		return nil, fmt.Errorf("encrypted attachment size mismatch: got %d, want %d", storedSize, wantStored)
	}
	if rs, ok := src.(io.ReadSeeker); ok {
		return &decryptedAttachmentReadSeeker{
			closer:        src,
			src:           rs,
			gcm:           gcm,
			scope:         scope,
			chunkSize:     chunkSize,
			plainSize:     plainSize,
			storedSize:    storedSize,
			nextEncOffset: attachmentStreamHeaderSize,
			curChunkIdx:   -1,
			encBuf:        make([]byte, attachmentChunkOverhead+chunkSize),
			plainBuf:      make([]byte, 0, chunkSize),
		}, nil
	}
	return &decryptedAttachmentStreamCloser{
		closer: src,
		r: &decryptedAttachmentReader{
			src:        src,
			gcm:        gcm,
			scope:      scope,
			chunkSize:  chunkSize,
			headerRead: true,
			encBuf:     make([]byte, attachmentChunkOverhead+chunkSize+1),
			plainBuf:   make([]byte, 0, chunkSize),
		},
	}, nil
}

type decryptedAttachmentStreamCloser struct {
	closer io.Closer
	r      *decryptedAttachmentReader
}

func (c *decryptedAttachmentStreamCloser) Read(p []byte) (int, error) {
	return c.r.Read(p)
}

func (c *decryptedAttachmentStreamCloser) Close() error {
	return c.closer.Close()
}

type decryptedAttachmentReadSeeker struct {
	closer        io.Closer
	src           io.ReadSeeker
	gcm           cipher.AEAD
	scope         AttachmentStreamScope
	chunkSize     int
	plainSize     int64
	storedSize    int64
	pos           int64
	nextEncOffset int64
	curChunkIdx   int64
	encBuf        []byte
	plainBuf      []byte
}

func (r *decryptedAttachmentReadSeeker) Close() error {
	return r.closer.Close()
}

func (r *decryptedAttachmentReadSeeker) Seek(offset int64, whence int) (int64, error) {
	var target int64
	switch whence {
	case io.SeekStart:
		target = offset
	case io.SeekCurrent:
		target = r.pos + offset
	case io.SeekEnd:
		target = r.plainSize + offset
	default:
		return 0, fmt.Errorf("invalid seek whence %d", whence)
	}
	if target < 0 {
		return 0, errors.New("seek before start of attachment")
	}
	r.pos = target
	return r.pos, nil
}

func (r *decryptedAttachmentReadSeeker) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.pos >= r.plainSize {
		return 0, io.EOF
	}
	chunkIdx := r.pos / int64(r.chunkSize)
	if chunkIdx != r.curChunkIdx {
		if err := r.loadChunk(uint64(chunkIdx)); err != nil {
			return 0, err
		}
	}
	inChunk := int(r.pos % int64(r.chunkSize))
	if inChunk >= len(r.plainBuf) {
		return 0, io.EOF
	}
	n := copy(p, r.plainBuf[inChunk:])
	r.pos += int64(n)
	return n, nil
}

func (r *decryptedAttachmentReadSeeker) loadChunk(chunkIdx uint64) error {
	totalChunks := uint64(1)
	if r.plainSize > 0 {
		totalChunks = uint64((r.plainSize + int64(r.chunkSize) - 1) / int64(r.chunkSize))
	}
	isFinal := chunkIdx == totalChunks-1
	fullEncChunk := attachmentChunkOverhead + r.chunkSize
	wantEncOffset := int64(attachmentStreamHeaderSize) + int64(chunkIdx)*int64(fullEncChunk)
	if r.nextEncOffset != wantEncOffset {
		if _, err := r.src.Seek(wantEncOffset, io.SeekStart); err != nil {
			r.nextEncOffset = -1
			return fmt.Errorf("seek attachment chunk %d: %w", chunkIdx, err)
		}
		r.nextEncOffset = wantEncOffset
	}
	wantPlainLen := int64(r.chunkSize)
	if isFinal {
		wantPlainLen = r.plainSize - int64(chunkIdx)*int64(r.chunkSize)
	}
	wantEncLen := attachmentChunkOverhead + int(wantPlainLen)
	if _, err := io.ReadFull(r.src, r.encBuf[:wantEncLen]); err != nil {
		r.nextEncOffset = -1
		return fmt.Errorf("read attachment chunk %d: %w", chunkIdx, err)
	}
	r.nextEncOffset += int64(wantEncLen)
	if isFinal && r.storedSize < 0 {
		var extra [1]byte
		n, err := r.src.Read(extra[:])
		if n > 0 || (err != nil && !errors.Is(err, io.EOF)) {
			r.nextEncOffset = -1
			return errors.New("unexpected trailing bytes in encrypted attachment")
		}
	}
	aad, err := AttachmentChunkAAD(r.scope, uint32(r.chunkSize), chunkIdx, isFinal)
	if err != nil {
		return err
	}
	plain, err := r.gcm.Open(r.plainBuf[:0], r.encBuf[:SecretNonceSizeBytes], r.encBuf[SecretNonceSizeBytes:wantEncLen], aad)
	if err != nil {
		return fmt.Errorf("decrypt attachment chunk %d: %w", chunkIdx, err)
	}
	r.plainBuf = plain
	r.curChunkIdx = int64(chunkIdx)
	return nil
}
