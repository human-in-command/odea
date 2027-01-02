package content

import (
	"context"
	"errors"
	"fmt"
	"io"

	"odea/server/internal/domain"
)

type streamErrRecorder struct {
	src io.Reader
	err error
}

func (s *streamErrRecorder) Read(buf []byte) (int, error) {
	n, err := s.src.Read(buf)
	if err != nil && !errors.Is(err, io.EOF) && s.err == nil {
		s.err = err
	}
	return n, err
}

func (r *Reencryptor) runAttachmentsPass(ctx context.Context, total *ReencryptReport) error {
	var afterID int64
	limit := r.effectiveBatchSize()
	for {
		atts, err := r.contentStore.ListAttachmentsForReencrypt(ctx, r.target, r.ring, afterID, limit, false)
		if err != nil {
			return fmt.Errorf("list attachments after %d: %w", afterID, err)
		}
		if len(atts) == 0 {
			return nil
		}
		var batch ReencryptReport
		for _, att := range atts {
			afterID = att.ID
			if err := r.reencryptAttachment(ctx, att, &batch); err != nil {
				return fmt.Errorf("re-encrypt attachment %d: %w", att.ID, err)
			}
		}
		total.add(batch)
		if r.afterBatch != nil {
			if err := r.afterBatch("attachments", *total); err != nil {
				return err
			}
		}
	}
}

func (r *Reencryptor) runAttachmentsBatch(ctx context.Context, afterID int64, limit int, actionableOnly bool) (ReencryptReport, error) {
	atts, err := r.contentStore.ListAttachmentsForReencrypt(ctx, r.target, r.ring, afterID, limit, actionableOnly)
	if err != nil {
		return ReencryptReport{}, err
	}
	var report ReencryptReport
	for _, att := range atts {
		if err := r.reencryptAttachment(ctx, att, &report); err != nil {
			return report, err
		}
	}
	return report, nil
}

func (r *Reencryptor) reencryptAttachment(ctx context.Context, att domain.Attachment, report *ReencryptReport) error {
	if r.target == domain.ContentReencryptTargetPlain && att.ContentKeyID == nil {
		report.Current++
		return nil
	}
	plainName, err := domain.DecryptAttachmentName(r.ring, att.ThreadID, att.ContentKeyID, att.Name)
	if err != nil {
		report.Unreadable++
		return nil
	}
	if r.objects == nil {
		return errors.New("ODEA_S3_ENDPOINT or ODEA_ATTACHMENTS_DIR is required to re-encrypt attachment files")
	}
	src, meta, err := r.objects.Get(ctx, att.ObjectKey)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			report.Gone++
			return nil
		}
		return fmt.Errorf("read attachment object %q: %w", att.ObjectKey, err)
	}

	plainReader, err := r.openAttachmentPlainReader(att, meta.SizeBytes, src)
	if err != nil {
		_ = src.Close()
		report.Unreadable++
		return nil
	}

	if r.target == domain.ContentReencryptTargetEncrypt && att.ContentKeyID != nil && *att.ContentKeyID == r.ring.ActiveKeyID {
		return r.verifyCurrentAttachment(att, plainReader, report)
	}

	return r.rewriteAttachment(ctx, att, plainName, plainReader, report)
}

func (r *Reencryptor) openAttachmentPlainReader(att domain.Attachment, storedSize int64, src io.ReadCloser) (io.ReadCloser, error) {
	if domain.ContentStorageFormOf(att.ContentKeyID) == domain.ContentFormPlain {
		return src, nil
	}
	scope := domain.AttachmentStreamScope{ThreadID: att.ThreadID, ObjectKey: att.ObjectKey}
	return domain.OpenEncryptedAttachmentStream(r.ring, *att.ContentKeyID, scope, att.SizeBytes, storedSize, src)
}

func (r *Reencryptor) verifyCurrentAttachment(att domain.Attachment, plainReader io.ReadCloser, report *ReencryptReport) error {
	meter := newPlainStreamMeter(plainReader)
	_, copyErr := io.Copy(io.Discard, meter)
	_ = plainReader.Close()
	if copyErr != nil || !attachmentPlainMatches(att, meter) {
		report.Unreadable++
		return nil
	}
	report.Current++
	return nil
}

func (r *Reencryptor) rewriteAttachment(ctx context.Context, att domain.Attachment, plainName string, plainReader io.ReadCloser, report *ReencryptReport) error {
	nextObjectKey, err := newAttachmentObjectKey(att.ThreadID, plainName)
	if err != nil {
		_ = plainReader.Close()
		return err
	}

	recorder := &streamErrRecorder{src: plainReader}
	meter := newPlainStreamMeter(recorder)

	var (
		nextName  string
		nextKeyID *string
		putErr    error
	)
	if r.target == domain.ContentReencryptTargetPlain {
		nextName = plainName
		_, putErr = r.objects.Put(ctx, nextObjectKey, att.ContentType, att.SizeBytes, meter)
	} else {
		nextName, nextKeyID, err = domain.EncryptAttachmentName(domain.ContentEncryptionOn, r.ring, att.ThreadID, plainName)
		if err != nil {
			_ = plainReader.Close()
			return err
		}
		encScope := domain.AttachmentStreamScope{ThreadID: att.ThreadID, ObjectKey: nextObjectKey}
		encReader, encErr := domain.NewEncryptedAttachmentReader(r.ring, encScope, meter)
		if encErr != nil {
			_ = plainReader.Close()
			return encErr
		}
		encSize := domain.EncryptedAttachmentSize(att.SizeBytes, domain.AttachmentChunkPlainSize)
		_, putErr = r.objects.PutEncrypted(ctx, nextObjectKey, encSize, encReader)
	}
	_ = plainReader.Close()

	if recorder.err != nil {
		_ = r.objects.Delete(ctx, nextObjectKey)
		report.Unreadable++
		return nil
	}
	if putErr != nil {
		_ = r.objects.Delete(ctx, nextObjectKey)
		return fmt.Errorf("write attachment object %q: %w", nextObjectKey, putErr)
	}
	if !attachmentPlainMatches(att, meter) {
		_ = r.objects.Delete(ctx, nextObjectKey)
		report.Unreadable++
		return nil
	}

	var swapped bool
	if err := r.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var swapErr error
		swapped, swapErr = r.contentStore.SwapAttachmentEncryption(
			txCtx, att.ID, att.ObjectKey, att.ContentKeyID, nextName, nextObjectKey, nextKeyID,
		)
		return swapErr
	}); err != nil {
		_ = r.objects.Delete(ctx, nextObjectKey)
		return err
	}
	if !swapped {
		_ = r.objects.Delete(ctx, nextObjectKey)
		report.Gone++
		return nil
	}

	_ = r.objects.Delete(ctx, att.ObjectKey)
	if r.target == domain.ContentReencryptTargetPlain {
		report.Decrypted++
	} else {
		report.Resealed++
	}
	return nil
}

func attachmentPlainMatches(att domain.Attachment, meter *plainStreamMeter) bool {
	if meter.size != att.SizeBytes {
		return false
	}
	if att.SHA256 != "" && meter.sha256Hex() != att.SHA256 {
		return false
	}
	return true
}
