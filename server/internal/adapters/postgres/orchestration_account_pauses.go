package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
)

// The caller's lock on the account row orders two writers.
func writeAccountPauses(ctx context.Context, querier Querier, accountID int64, pauses domain.AccountPauses) error {
	if pauses.EndTrial {
		if _, err := querier.Exec(ctx, `
			UPDATE tool_account_pauses SET trial_until = NULL WHERE tool_account_id = $1 AND quota_key = ''
		`, accountID); err != nil {
			return fmt.Errorf("end trial of account %d: %w", accountID, err)
		}
	}
	kept := make([]string, 0, len(pauses.Quotas))
	for _, write := range pauses.Quotas {
		kept = append(kept, write.Quota)
	}
	if _, err := querier.Exec(ctx, `
		DELETE FROM tool_account_pauses
		WHERE tool_account_id = $1 AND quota_key <> '' AND quota_key <> ALL($2::text[])
	`, accountID, kept); err != nil {
		return fmt.Errorf("lift quota pauses of account %d: %w", accountID, err)
	}
	for _, write := range pauses.Quotas {
		if err := writeQuotaPause(ctx, querier, accountID, write); err != nil {
			return err
		}
	}
	return nil
}

func writeQuotaPause(ctx context.Context, querier Querier, accountID int64, write domain.QuotaPauseWrite) error {
	var (
		attempts *int
		until    any
		pausedAt any
		reason   *string
		stated   *bool
	)
	if pause := write.Backoff; pause != nil {
		attempts, until, reason, stated = &pause.N, pause.Until, &pause.Reason, &pause.Stated
		if !pause.At.IsZero() {
			pausedAt = pause.At
		}
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO tool_account_pauses AS p
		       (tool_account_id, quota_key, backoff_attempts, backoff_until, backoff_reason, backoff_stated, backoff_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (tool_account_id, quota_key) DO UPDATE
		SET backoff_attempts = EXCLUDED.backoff_attempts,
		    backoff_until = EXCLUDED.backoff_until,
		    backoff_reason = EXCLUDED.backoff_reason,
		    backoff_stated = EXCLUDED.backoff_stated,
		    backoff_at = EXCLUDED.backoff_at,
		    trial_until = CASE WHEN $8 THEN NULL ELSE p.trial_until END
	`, accountID, write.Quota, attempts, until, reason, stated, pausedAt, write.EndTrial); err != nil {
		return fmt.Errorf("write pause of account %d, quota %q: %w", accountID, write.Quota, err)
	}
	return nil
}

func readAccountCapabilities(ctx context.Context, querier Querier, accountID int64) ([]byte, error) {
	var capabilities []byte
	if err := querier.QueryRow(ctx, `
		SELECT tool_account_capabilities(id, capabilities) FROM tool_accounts WHERE id = $1
	`, accountID).Scan(&capabilities); err != nil {
		return nil, fmt.Errorf("read capabilities of account %d: %w", accountID, err)
	}
	return capabilities, nil
}
