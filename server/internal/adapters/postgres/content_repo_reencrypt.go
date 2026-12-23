package postgres

// ContentRepo key replacement: the walk over encrypted payloads.

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
)

// LockSecretEnvelopes locks the payload rows only, not their secrets: a claim
// locks the secret first and then deletes the payload.
func (r *ContentRepo) LockSecretEnvelopes(ctx context.Context, afterSecretID int64, limit int) ([]domain.StoredSecretEnvelope, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT sp.secret_id, s.thread_id, sp.ciphertext, sp.nonce, sp.key_id
		FROM secret_plaintexts sp
		JOIN secrets s ON s.id = sp.secret_id
		WHERE sp.secret_id > $1
		ORDER BY sp.secret_id
		LIMIT $2
		FOR UPDATE OF sp
	`, afterSecretID, limit)
	if err != nil {
		return nil, fmt.Errorf("lock secret envelopes after %d: %w", afterSecretID, err)
	}
	defer rows.Close()

	var out []domain.StoredSecretEnvelope
	for rows.Next() {
		var it domain.StoredSecretEnvelope
		if err := rows.Scan(&it.SecretID, &it.ThreadID, &it.Envelope.Ciphertext, &it.Envelope.Nonce, &it.Envelope.KeyID); err != nil {
			return nil, fmt.Errorf("scan secret envelope: %w", err)
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read secret envelopes: %w", err)
	}
	return out, nil
}

// ReplaceSecretEnvelope is an UPDATE on purpose: an erased payload has no row
// left, so it cannot come back.
func (r *ContentRepo) ReplaceSecretEnvelope(ctx context.Context, secretID int64, oldKeyID string, env domain.SecretEnvelope) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `
		UPDATE secret_plaintexts
		SET ciphertext = $1, nonce = $2, key_id = $3
		WHERE secret_id = $4 AND key_id = $5
	`, env.Ciphertext, env.Nonce, env.KeyID, secretID, oldKeyID)
	if err != nil {
		return false, fmt.Errorf("replace secret envelope %d: %w", secretID, err)
	}
	return tag.RowsAffected() == 1, nil
}
