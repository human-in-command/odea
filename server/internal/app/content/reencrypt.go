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

// ReencryptReport counts what one re-encryption pass found and did.
type ReencryptReport struct {
	Resealed   int // moved to the active key
	Current    int // already under the active key
	Unreadable int // no configured key opens them; left as they are
	Gone       int // erased while the pass was looking at them
}

// Reencryptor moves every stored encrypted content to the active key.
type Reencryptor struct {
	tx    ports.TxManager
	store contentports.SecretReencryptionStore
	ring  domain.SecretKeyRing
}

// NewReencryptor wires the pass.
func NewReencryptor(tx ports.TxManager, store contentports.SecretReencryptionStore, ring domain.SecretKeyRing) *Reencryptor {
	return &Reencryptor{tx: tx, store: store, ring: ring}
}

// Run walks all payloads, one transaction per batch. It keeps no progress of
// its own: the key id of each row is the progress, so running it again after an
// interruption finishes the work. On error the report holds the committed
// batches.
func (r *Reencryptor) Run(ctx context.Context) (ReencryptReport, error) {
	var total ReencryptReport
	var after int64
	for {
		batch, last, err := r.runBatch(ctx, after)
		if err != nil {
			return total, fmt.Errorf("re-encrypt after secret %d: %w", after, err)
		}
		if last == after {
			return total, nil
		}
		after = last
		total.Resealed += batch.Resealed
		total.Current += batch.Current
		total.Unreadable += batch.Unreadable
		total.Gone += batch.Gone
	}
}

func (r *Reencryptor) runBatch(ctx context.Context, after int64) (ReencryptReport, int64, error) {
	var report ReencryptReport
	last := after
	err := r.tx.WithinTx(ctx, func(txCtx context.Context) error {
		report, last = ReencryptReport{}, after
		rows, err := r.store.LockSecretEnvelopes(txCtx, after, reencryptBatchSize)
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
