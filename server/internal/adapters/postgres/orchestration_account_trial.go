package postgres

import (
	"context"
	"fmt"
	"time"
)

// ClaimAccountTrial takes the single trial of a quota ("": the whole account) in
// one statement, so that two launches never both hold it.
func (r *OrchestrationRepo) ClaimAccountTrial(ctx context.Context, accountID int64, quota string, now, until time.Time) (bool, error) {
	querier := QuerierFromContext(ctx, r.pool)
	tag, err := querier.Exec(ctx, `
		INSERT INTO tool_account_pauses AS p (tool_account_id, quota_key, trial_until)
		VALUES ($1, $2, $3)
		ON CONFLICT (tool_account_id, quota_key) DO UPDATE
		SET trial_until = EXCLUDED.trial_until
		WHERE p.trial_until IS NULL OR p.trial_until <= $4
	`, accountID, quota, until.UTC(), now.UTC())
	if err != nil {
		return false, fmt.Errorf("claim trial of account %d: %w", accountID, err)
	}
	return tag.RowsAffected() == 1, nil
}
