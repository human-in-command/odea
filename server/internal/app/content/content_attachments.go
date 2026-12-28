package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"path"
	"strings"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// Attachment upload, metadata and object access.

type UploadAttachmentInput struct {
	Name        string
	ContentType string
	// Data holds a fully buffered payload. Prefer Body for large uploads.
	Data []byte
	// Body streams the payload to the object store without buffering it in
	// memory. Size is the declared length, or -1 when unknown. Release, when set,
	// frees the underlying source (for example a spooled multipart part).
	Body               io.Reader
	Size               int64
	Release            func()
	SkipCarrierMessage bool
}

func (in UploadAttachmentInput) Close() {
	if in.Release != nil {
		in.Release()
	}
}

// --- Attachments ---

// UploadAttachment stores binary content in ObjectStore outside any DB
// transaction, then persists metadata in PostgreSQL.
func (s *Service) UploadAttachment(ctx context.Context, actor domain.Actor, threadID int64, in UploadAttachmentInput) (domain.Attachment, error) {
	thread, draft, err := s.storeUpload(ctx, actor, threadID, in)
	if err != nil {
		return domain.Attachment{}, err
	}
	att, err := s.recordAttachment(ctx, thread, draft, in.SkipCarrierMessage)
	if err != nil {
		// Best-effort cleanup of orphaned S3 object on DB failure.
		_ = s.objects.Delete(ctx, draft.ObjectKey)
		return domain.Attachment{}, err
	}
	return att, nil
}

func (s *Service) storeUpload(ctx context.Context, actor domain.Actor, threadID int64, upload UploadAttachmentInput) (domain.ThreadSummary, domain.Attachment, error) {
	none := func(err error) (domain.ThreadSummary, domain.Attachment, error) {
		return domain.ThreadSummary{}, domain.Attachment{}, err
	}
	if s.objects == nil {
		return none(fmt.Errorf("object store is not configured"))
	}
	thread, agentID, sessionID, err := s.requireThreadWriter(ctx, actor, threadID)
	if err != nil {
		return none(err)
	}
	payload, err := readUploadPayload(upload)
	if err != nil {
		return none(err)
	}
	name, ref := domain.ValidateAttachmentName(upload.Name)
	if ref != nil {
		return none(ref)
	}
	// Never trust client-supplied Content-Type: detect strictly from magic bytes / UTF-8 text.
	contentType := domain.DetectAttachmentContentType(payload.header)
	objectKey, err := newAttachmentObjectKey(threadID, name)
	if err != nil {
		return none(err)
	}
	meta, err := s.storeAttachmentObject(ctx, threadID, objectKey, contentType, payload)
	if err != nil {
		return none(err)
	}
	return thread, domain.Attachment{
		ThreadID:       threadID,
		Name:           name,
		ContentType:    contentType,
		SizeBytes:      meta.SizeBytes,
		SHA256:         meta.SHA256,
		ObjectKey:      meta.Key,
		CreatedBy:      agentID,
		CreatedSession: sessionID,
	}, nil
}

// uploadPayload is an upload once its first bytes are known.
type uploadPayload struct {
	header   []byte
	body     io.Reader
	declared int64
	streamed bool
}

// readUploadPayload reads the head of the content and refuses an empty or
// declared too large upload.
func readUploadPayload(in UploadAttachmentInput) (uploadPayload, error) {
	payload := uploadPayload{header: in.Data, declared: int64(len(in.Data)), body: bytes.NewReader(in.Data)}
	if in.Body != nil {
		if in.Size > apiv3.AttachmentMaxBytes {
			return uploadPayload{}, domain.AttachmentTooLargeRefusal()
		}
		peek := make([]byte, attachmentSniffBytes)
		n, rerr := io.ReadFull(in.Body, peek)
		if rerr != nil && !errors.Is(rerr, io.EOF) && !errors.Is(rerr, io.ErrUnexpectedEOF) {
			return uploadPayload{}, fmt.Errorf("read attachment header: %w", rerr)
		}
		payload = uploadPayload{
			header:   peek[:n],
			declared: in.Size,
			body:     io.MultiReader(bytes.NewReader(peek[:n]), in.Body),
			streamed: true,
		}
	}
	if refusal := domain.AttachmentPayloadRefusal(len(payload.header), payload.declared); refusal != nil {
		return uploadPayload{}, refusal
	}
	return payload, nil
}

func newAttachmentObjectKey(threadID int64, name string) (string, error) {
	keyRand, err := shared.RandomHex(16)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(path.Ext(name))
	if len(ext) > 12 {
		ext = ""
	}
	return fmt.Sprintf("threads/%d/%s%s", threadID, keyRand, ext), nil
}

type plainStreamMeter struct {
	r      io.Reader
	hasher hash.Hash
	size   int64
}

func newPlainStreamMeter(r io.Reader) *plainStreamMeter {
	return &plainStreamMeter{r: r, hasher: sha256.New()}
}

func (m *plainStreamMeter) Read(p []byte) (int, error) {
	n, err := m.r.Read(p)
	if n > 0 {
		m.size += int64(n)
		_, _ = m.hasher.Write(p[:n])
	}
	return n, err
}

func (m *plainStreamMeter) sha256Hex() string {
	return hex.EncodeToString(m.hasher.Sum(nil))
}

// storeAttachmentObject uploads the payload to S3/MinIO, outside the database
// transaction, and removes what it refuses.
func (s *Service) storeAttachmentObject(ctx context.Context, threadID int64, objectKey, contentType string, payload uploadPayload) (ports.ObjectMeta, error) {
	body := payload.body
	if payload.streamed {
		// Never store more than the ceiling, even when the declared size lies.
		body = &ceilingReader{r: body, remaining: apiv3.AttachmentMaxBytes + 1}
	}
	if s.contentEncryption == domain.ContentEncryptionOn {
		meter := newPlainStreamMeter(body)
		scope := domain.AttachmentStreamScope{ThreadID: threadID, ObjectKey: objectKey}
		encBody, err := domain.NewEncryptedAttachmentReader(s.secretKeys, scope, meter)
		if err != nil {
			return ports.ObjectMeta{}, fmt.Errorf("init encrypted attachment stream: %w", err)
		}
		encDeclared := domain.EncryptedAttachmentSize(payload.declared, domain.AttachmentChunkPlainSize)
		meta, err := s.objects.PutEncrypted(ctx, objectKey, encDeclared, encBody)
		if err != nil {
			_ = s.objects.Delete(ctx, objectKey)
			return ports.ObjectMeta{}, fmt.Errorf("store encrypted attachment object: %w", err)
		}
		if meter.size > apiv3.AttachmentMaxBytes {
			_ = s.objects.Delete(ctx, objectKey)
			return ports.ObjectMeta{}, domain.AttachmentTooLargeRefusal()
		}
		return ports.ObjectMeta{
			Key:         meta.Key,
			ContentType: contentType,
			SizeBytes:   meter.size,
			SHA256:      meter.sha256Hex(),
			Encrypted:   true,
		}, nil
	}
	meta, err := s.objects.Put(ctx, objectKey, contentType, payload.declared, body)
	if err != nil {
		_ = s.objects.Delete(ctx, objectKey)
		return ports.ObjectMeta{}, fmt.Errorf("store attachment object: %w", err)
	}
	if meta.SizeBytes > apiv3.AttachmentMaxBytes {
		_ = s.objects.Delete(ctx, objectKey)
		return ports.ObjectMeta{}, domain.AttachmentTooLargeRefusal()
	}
	return meta, nil
}

// recordAttachment writes the metadata, and the message that carries the file
// unless it is skipped, in one transaction.
func (s *Service) recordAttachment(ctx context.Context, thread domain.ThreadSummary, draft domain.Attachment, skipCarrier bool) (domain.Attachment, error) {
	storedName, keyID, err := domain.EncryptAttachmentName(s.contentEncryption, s.secretKeys, thread.ID, draft.Name)
	if err != nil {
		return domain.Attachment{}, err
	}
	plainName := draft.Name
	dbDraft := draft
	dbDraft.Name = storedName
	dbDraft.ContentKeyID = keyID

	now := s.clock.Now().UTC()
	var att domain.Attachment
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if !skipCarrier {
			carrierText := fmt.Sprintf("1 attachment: %s (%d B, %s)", plainName, dbDraft.SizeBytes, dbDraft.ContentType)
			agentID := dbDraft.CreatedBy
			msgID, err := s.stores.ThreadMessages.AppendThreadMessage(
				txCtx, thread, domain.MessageKindMessage, &agentID, dbDraft.CreatedSession, nil, nil, carrierText, nil, nil, nil, now,
			)
			if err != nil {
				return err
			}
			dbDraft.MessageID = &msgID
		}
		created, err := s.stores.Attachments.CreateAttachment(txCtx, dbDraft, now)
		if err != nil {
			return err
		}
		att = created
		return nil
	})
	if err != nil {
		return domain.Attachment{}, err
	}
	if err := s.decryptAttachment(&att); err != nil {
		return domain.Attachment{}, err
	}
	return att, nil
}

func (s *Service) ListAttachments(ctx context.Context, actor domain.Actor, threadID int64, includeArchived bool, limit int) ([]domain.Attachment, error) {
	if _, err := s.requireThreadReadable(ctx, actor, threadID); err != nil {
		return nil, err
	}
	list, err := s.stores.Attachments.ListAttachments(ctx, threadID, includeArchived, clampLimit(limit))
	if err != nil {
		return nil, err
	}
	for i := range list {
		if err := s.decryptAttachment(&list[i]); err != nil {
			return nil, err
		}
	}
	return list, nil
}

// GetAttachmentMetadata verifies thread readability and returns attachment
// metadata without opening the underlying object stream.
func (s *Service) GetAttachmentMetadata(ctx context.Context, actor domain.Actor, threadID, attID int64) (domain.Attachment, error) {
	if _, err := s.requireThreadReadable(ctx, actor, threadID); err != nil {
		return domain.Attachment{}, err
	}
	att, err := s.stores.Attachments.GetAttachment(ctx, threadID, attID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Attachment{}, domain.NotFound(apiv3.CodeAttachmentMissing, "Attachment not found.", "Verify the attachment ID.")
		}
		return domain.Attachment{}, err
	}
	if err := s.decryptAttachment(&att); err != nil {
		return domain.Attachment{}, err
	}
	return att, nil
}

// GetAttachmentMetadataByToken returns attachment metadata after the HTTP
// layer has verified a short-lived HMAC token bound to (threadID, attID).
func (s *Service) GetAttachmentMetadataByToken(ctx context.Context, threadID, attID int64) (domain.Attachment, error) {
	att, err := s.stores.Attachments.GetAttachment(ctx, threadID, attID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Attachment{}, domain.NotFound(apiv3.CodeAttachmentMissing, "Attachment not found.", "Verify the attachment ID.")
		}
		return domain.Attachment{}, err
	}
	if err := s.decryptAttachment(&att); err != nil {
		return domain.Attachment{}, err
	}
	return att, nil
}

func (s *Service) OpenAttachmentObject(ctx context.Context, att domain.Attachment) (io.ReadCloser, error) {
	if s.objects == nil {
		return nil, fmt.Errorf("object store is not configured")
	}
	rc, meta, err := s.objects.Get(ctx, att.ObjectKey)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NotFound(apiv3.CodeAttachmentMissing, "Attachment object is missing from storage.", "Re-upload the attachment.")
		}
		return nil, fmt.Errorf("read attachment object: %w", err)
	}
	if domain.ContentStorageFormOf(att.ContentKeyID) == domain.ContentFormPlain {
		return rc, nil
	}
	scope := domain.AttachmentStreamScope{ThreadID: att.ThreadID, ObjectKey: att.ObjectKey}
	dec, err := domain.OpenEncryptedAttachmentStream(s.secretKeys, *att.ContentKeyID, scope, att.SizeBytes, meta.SizeBytes, rc)
	if err != nil {
		_ = rc.Close() // close source stream when decryption setup fails (#1838)
		return nil, fmt.Errorf("open encrypted attachment object: %w", err)
	}
	return dec, nil
}

func (s *Service) DownloadAttachment(ctx context.Context, actor domain.Actor, threadID, attID int64) (domain.Attachment, io.ReadCloser, error) {
	if s.objects == nil {
		return domain.Attachment{}, nil, fmt.Errorf("object store is not configured")
	}
	att, err := s.GetAttachmentMetadata(ctx, actor, threadID, attID)
	if err != nil {
		return domain.Attachment{}, nil, err
	}
	rc, err := s.OpenAttachmentObject(ctx, att)
	if err != nil {
		return domain.Attachment{}, nil, err
	}
	return att, rc, nil
}

// DownloadAttachmentByToken streams an attachment after the HTTP layer has
// verified a short-lived HMAC token bound to (threadID, attID).
func (s *Service) DownloadAttachmentByToken(ctx context.Context, threadID, attID int64) (domain.Attachment, io.ReadCloser, error) {
	if s.objects == nil {
		return domain.Attachment{}, nil, fmt.Errorf("object store is not configured")
	}
	att, err := s.GetAttachmentMetadataByToken(ctx, threadID, attID)
	if err != nil {
		return domain.Attachment{}, nil, err
	}
	rc, err := s.OpenAttachmentObject(ctx, att)
	if err != nil {
		return domain.Attachment{}, nil, err
	}
	return att, rc, nil
}
