package content

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

type sealedRow struct {
	id       int64
	aad      []byte
	envelope domain.SecretEnvelope
}

// envelopePass walks one table whose rows are always encrypted, whatever
// ODEA_CONTENT_ENCRYPTION says (#3296).
type envelopePass struct {
	table   string
	lock    func(ctx context.Context, after int64, limit int) ([]sealedRow, error)
	replace func(ctx context.Context, id int64, oldKeyID string, env domain.SecretEnvelope) (bool, error)
}

func (r *Reencryptor) WithCredentialStore(store contentports.CredentialReencryptionStore) *Reencryptor {
	r.credentials = store
	return r
}

func (r *Reencryptor) envelopePasses() []envelopePass {
	if r.keyState != domain.ContentKeyLasting {
		return nil
	}
	var passes []envelopePass
	if r.store != nil {
		passes = append(passes, envelopePass{table: "secret_plaintexts", lock: r.lockSecrets, replace: r.store.ReplaceSecretEnvelope})
	}
	if r.credentials != nil {
		passes = append(passes, envelopePass{
			table: "tool_account_credentials", lock: r.lockCredentials, replace: r.credentials.ReplaceToolAccountCredential,
		})
	}
	return passes
}

func (r *Reencryptor) lockSecrets(ctx context.Context, after int64, limit int) ([]sealedRow, error) {
	stored, err := r.store.LockSecretEnvelopes(ctx, after, limit)
	if err != nil {
		return nil, err
	}
	rows := make([]sealedRow, 0, len(stored))
	for _, secret := range stored {
		rows = append(rows, sealedRow{id: secret.SecretID, aad: domain.SecretAAD(secret.ThreadID), envelope: secret.Envelope})
	}
	return rows, nil
}

func (r *Reencryptor) lockCredentials(ctx context.Context, after int64, limit int) ([]sealedRow, error) {
	stored, err := r.credentials.LockToolAccountCredentials(ctx, after, limit)
	if err != nil {
		return nil, err
	}
	rows := make([]sealedRow, 0, len(stored))
	for _, credential := range stored {
		aad, err := domain.ToolAccountCredentialAAD(credential.OwnerUserID, credential.AccountID)
		if err != nil {
			return nil, err
		}
		rows = append(rows, sealedRow{id: credential.AccountID, aad: aad, envelope: credential.Envelope})
	}
	return rows, nil
}

func (r *Reencryptor) runEnvelopePass(ctx context.Context, pass envelopePass, total *ReencryptReport) error {
	var after int64
	for {
		batch, last, err := r.runEnvelopeBatch(ctx, pass, after)
		if err != nil {
			return fmt.Errorf("re-encrypt %s after %d: %w", pass.table, after, err)
		}
		if last == after {
			return nil
		}
		after = last
		total.add(batch)
		if r.afterBatch != nil {
			if err := r.afterBatch(pass.table, *total); err != nil {
				return err
			}
		}
	}
}

func (r *Reencryptor) runEnvelopeBatch(ctx context.Context, pass envelopePass, after int64) (ReencryptReport, int64, error) {
	var report ReencryptReport
	last := after
	limit := r.effectiveBatchSize()
	err := r.tx.WithinTx(ctx, func(txCtx context.Context) error {
		report, last = ReencryptReport{}, after
		rows, err := pass.lock(txCtx, after, limit)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if err := r.reencryptEnvelope(txCtx, pass, row, &report); err != nil {
				return err
			}
			last = row.id
		}
		return nil
	})
	return report, last, err
}

func (r *Reencryptor) reencryptEnvelope(ctx context.Context, pass envelopePass, row sealedRow, report *ReencryptReport) error {
	sealed, outcome, err := domain.ReencryptSecret(r.ring, row.aad, row.envelope)
	if err != nil {
		return fmt.Errorf("seal %s %d: %w", pass.table, row.id, err)
	}
	switch outcome {
	case domain.ReencryptCurrent:
		report.Current++
	case domain.ReencryptUnreadable:
		report.Unreadable++
	case domain.ReencryptResealed:
		written, err := pass.replace(ctx, row.id, row.envelope.KeyID, sealed)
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
