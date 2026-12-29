package content

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

// reencryptBatchSize bounds the rows one transaction locks and rewrites.
const reencryptBatchSize = 100

type ReencryptReport struct {
	Resealed   int // moved to the active key
	Decrypted  int
	Current    int // already under the active key
	Unreadable int // no configured key opens them; left as they are
	Gone       int // erased while the pass was looking at them
}

func (r *ReencryptReport) add(other ReencryptReport) {
	r.Resealed += other.Resealed
	r.Decrypted += other.Decrypted
	r.Current += other.Current
	r.Unreadable += other.Unreadable
	r.Gone += other.Gone
}

func (r *ReencryptReport) addBatch(batch contentports.ContentBatchResult) {
	r.Resealed += batch.Resealed
	r.Decrypted += batch.Decrypted
	r.Current += batch.Current
	r.Unreadable += batch.Unreadable
	r.Gone += batch.Gone
}

type Reencryptor struct {
	tx           ports.TxManager
	store        contentports.SecretReencryptionStore
	contentStore contentports.ContentReencryptionStore
	objects      ports.ObjectStore
	ring         domain.SecretKeyRing
	target       domain.ContentReencryptTarget
	keyState     domain.ContentKeyState
	batchLimit   int
	afterBatch   func(table string, report ReencryptReport) error
}

func NewReencryptor(tx ports.TxManager, store contentports.SecretReencryptionStore, ring domain.SecretKeyRing) *Reencryptor {
	return &Reencryptor{
		tx:         tx,
		store:      store,
		ring:       ring,
		target:     domain.ContentReencryptTargetSecrets,
		keyState:   domain.ContentKeyLasting,
		batchLimit: reencryptBatchSize,
	}
}

func (r *Reencryptor) WithContentStore(store contentports.ContentReencryptionStore) *Reencryptor {
	r.contentStore = store
	if store != nil && r.target == domain.ContentReencryptTargetSecrets {
		r.target = domain.ContentReencryptTargetEncrypt
	}
	return r
}

func (r *Reencryptor) WithObjectStore(objects ports.ObjectStore) *Reencryptor {
	r.objects = objects
	return r
}

func (r *Reencryptor) WithTarget(target domain.ContentReencryptTarget) *Reencryptor {
	if target != "" {
		r.target = target
	}
	return r
}

func (r *Reencryptor) WithKeyState(state domain.ContentKeyState) *Reencryptor {
	if state != "" {
		r.keyState = state
	}
	return r
}

func (r *Reencryptor) WithBatchSize(size int) *Reencryptor {
	if size > 0 {
		r.batchLimit = size
	}
	return r
}

func (r *Reencryptor) WithAfterBatchHook(hook func(table string, report ReencryptReport) error) *Reencryptor {
	r.afterBatch = hook
	return r
}

func (r *Reencryptor) effectiveBatchSize() int {
	if r.batchLimit > 0 {
		return r.batchLimit
	}
	return reencryptBatchSize
}

// Run walks all payloads, one transaction per batch. It keeps no progress of
// its own: the key id of each row is the progress, so running it again after an
// interruption finishes the work. On error the report holds the committed
// batches.
func (r *Reencryptor) Run(ctx context.Context) (ReencryptReport, error) {
	var total ReencryptReport
	if r.store != nil && r.keyState == domain.ContentKeyLasting {
		if err := r.runSecretsPass(ctx, &total); err != nil {
			return total, err
		}
	}
	if r.contentStore == nil || r.target == domain.ContentReencryptTargetSecrets {
		return total, nil
	}
	for _, table := range nonAttachmentContentTables() {
		if err := r.runTablePass(ctx, table, &total); err != nil {
			return total, err
		}
	}
	if err := r.runAttachmentsPass(ctx, &total); err != nil {
		return total, err
	}
	return total, nil
}

func (r *Reencryptor) RunNextBatch(ctx context.Context) (int, error) {
	changed := 0
	if r.store != nil && r.keyState == domain.ContentKeyLasting && len(r.ring.Keys) > 1 {
		var after int64
		for {
			batch, last, err := r.runSecretBatch(ctx, after)
			if err != nil {
				return changed, fmt.Errorf("background re-encrypt secrets: %w", err)
			}
			changed += batch.Resealed
			if last == after {
				break
			}
			after = last
		}
	}
	if r.contentStore == nil || r.target == domain.ContentReencryptTargetSecrets {
		return changed, nil
	}
	remaining := r.effectiveBatchSize()
	for _, table := range nonAttachmentContentTables() {
		if remaining <= 0 {
			return changed, nil
		}
		var batch contentports.ContentBatchResult
		err := r.tx.WithinTx(ctx, func(txCtx context.Context) error {
			var batchErr error
			batch, batchErr = r.contentStore.ReencryptTableBatch(
				txCtx, table, r.target, r.ring, contentports.ContentBatchCursor{}, remaining, true,
			)
			return batchErr
		})
		if err != nil {
			return changed, fmt.Errorf("background re-encrypt %s: %w", table, err)
		}
		changed += batch.Resealed + batch.Decrypted
		remaining -= batch.Scanned
	}
	if remaining > 0 && r.objects != nil {
		attReport, err := r.runAttachmentsBatch(ctx, 0, remaining, true)
		if err != nil {
			return changed, fmt.Errorf("background re-encrypt attachments: %w", err)
		}
		changed += attReport.Resealed + attReport.Decrypted
	}
	return changed, nil
}

func (r *Reencryptor) runSecretsPass(ctx context.Context, total *ReencryptReport) error {
	var after int64
	for {
		batch, last, err := r.runSecretBatch(ctx, after)
		if err != nil {
			return fmt.Errorf("re-encrypt after secret %d: %w", after, err)
		}
		if last == after {
			return nil
		}
		after = last
		total.add(batch)
		if r.afterBatch != nil {
			if err := r.afterBatch("secret_plaintexts", *total); err != nil {
				return err
			}
		}
	}
}

func (r *Reencryptor) runTablePass(ctx context.Context, table string, total *ReencryptReport) error {
	var cursor contentports.ContentBatchCursor
	limit := r.effectiveBatchSize()
	for {
		var batch contentports.ContentBatchResult
		err := r.tx.WithinTx(ctx, func(txCtx context.Context) error {
			var batchErr error
			batch, batchErr = r.contentStore.ReencryptTableBatch(
				txCtx, table, r.target, r.ring, cursor, limit, false,
			)
			return batchErr
		})
		if err != nil {
			return fmt.Errorf("re-encrypt %s after (%d,%d): %w", table, cursor.ID, cursor.SubID, err)
		}
		if batch.Scanned == 0 {
			return nil
		}
		cursor = batch.NextCursor
		total.addBatch(batch)
		if r.afterBatch != nil {
			if err := r.afterBatch(table, *total); err != nil {
				return err
			}
		}
	}
}

func (r *Reencryptor) runSecretBatch(ctx context.Context, after int64) (ReencryptReport, int64, error) {
	var report ReencryptReport
	last := after
	limit := r.effectiveBatchSize()
	err := r.tx.WithinTx(ctx, func(txCtx context.Context) error {
		report, last = ReencryptReport{}, after
		rows, err := r.store.LockSecretEnvelopes(txCtx, after, limit)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if err := r.reencryptRow(txCtx, row, &report); err != nil {
				return err
			}
			last = row.SecretID
		}
		return nil
	})
	return report, last, err
}

func (r *Reencryptor) reencryptRow(ctx context.Context, row domain.StoredSecretEnvelope, report *ReencryptReport) error {
	sealed, outcome, err := domain.ReencryptSecret(r.ring, domain.SecretAAD(row.ThreadID), row.Envelope)
	if err != nil {
		return fmt.Errorf("seal secret %d: %w", row.SecretID, err)
	}
	switch outcome {
	case domain.ReencryptCurrent:
		report.Current++
	case domain.ReencryptUnreadable:
		report.Unreadable++
	case domain.ReencryptResealed:
		written, err := r.store.ReplaceSecretEnvelope(ctx, row.SecretID, row.Envelope.KeyID, sealed)
		if err != nil {
			return err
		}
		if written {
			report.Resealed++
		} else {
			report.Gone++
		}
	}
	return nil
}

func nonAttachmentContentTables() []string {
	all := domain.ContentKeyTableNames()
	out := make([]string, 0, len(all))
	for _, table := range all {
		if table == "attachments" {
			continue
		}
		out = append(out, table)
	}
	return out
}
