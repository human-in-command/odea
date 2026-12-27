package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

// ClaimAccountTrial takes the single trial of a free account's quota ("" for the
// whole account) until a moment: one statement, so that two launches never both
// hold it. It writes only that "trial" key of the capabilities.
func (r *OrchestrationRepo) ClaimAccountTrial(ctx context.Context, accountID int64, quota string, now, until time.Time) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	path := []string{domain.TrialKey}
	if quota != "" {
		path = []string{domain.QuotaPauseKey, quota, domain.TrialKey}
	}
	tag, err := q.Exec(ctx, `
		UPDATE tool_accounts
		SET capabilities = jsonb_set(COALESCE(capabilities, '{}'::jsonb), $4::text[],
		                             jsonb_build_object('until', $3::text), true)
		WHERE id = $1
		  AND (jsonb_typeof(capabilities #> $4::text[]) IS DISTINCT FROM 'object'
		       OR (capabilities #>> ($4::text[] || 'until'::text))::timestamptz <= $2)
	`, accountID, now.UTC(), until.UTC().Format(time.RFC3339Nano), path)
	if err != nil {
		return false, fmt.Errorf("claim trial of account %d: %w", accountID, err)
	}
	return tag.RowsAffected() == 1, nil
}
