package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

var _ contentports.CredentialReencryptionStore = (*ContentRepo)(nil)

func (r *ContentRepo) LockToolAccountCredentials(ctx context.Context, afterAccountID int64, limit int) ([]domain.StoredToolAccountCredential, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT c.tool_account_id, ta.owner_user_id, c.ciphertext, c.nonce, c.key_id
		FROM tool_account_credentials c
		JOIN tool_accounts ta ON ta.id = c.tool_account_id
		WHERE c.tool_account_id > $1
		ORDER BY c.tool_account_id
		LIMIT $2
		FOR UPDATE OF c
	`, afterAccountID, limit)
	if err != nil {
		return nil, fmt.Errorf("lock account credentials after %d: %w", afterAccountID, err)
	}
	defer rows.Close()

	var out []domain.StoredToolAccountCredential
	for rows.Next() {
		var row domain.StoredToolAccountCredential
		if err := rows.Scan(&row.AccountID, &row.OwnerUserID, &row.Envelope.Ciphertext, &row.Envelope.Nonce, &row.Envelope.KeyID); err != nil {
			return nil, fmt.Errorf("scan account credential: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read account credentials: %w", err)
	}
	return out, nil
}

func (r *ContentRepo) ReplaceToolAccountCredential(ctx context.Context, accountID int64, oldKeyID string, env domain.SecretEnvelope) (bool, error) {
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE tool_account_credentials
		SET ciphertext = $1, nonce = $2, key_id = $3
		WHERE tool_account_id = $4 AND key_id = $5
	`, env.Ciphertext, env.Nonce, env.KeyID, accountID, oldKeyID)
	if err != nil {
		return false, fmt.Errorf("replace credential of account %d: %w", accountID, err)
	}
	return tag.RowsAffected() == 1, nil
}
