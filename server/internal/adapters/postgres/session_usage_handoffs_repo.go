package postgres

import (
	"context"
	"fmt"
	"time"

	sessionports "odea/server/internal/ports/session"
)

// ListOwnerHandoffUsage lists the handoffs an owner requested in [since, until),
// reduced to the columns the usage screen counts.
func (r *SessionRepo) ListOwnerHandoffUsage(
	ctx context.Context,
	ownerUserID int64,
	since, until time.Time,
) ([]sessionports.HandoffUsageRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT trigger_kind, state, COALESCE(end_mode, ''), requested_at, done_at,
		       deposited_at, action_id IS NOT NULL
		FROM handoffs
		WHERE owner_user_id = $1
		  AND requested_at >= $2
		  AND requested_at < $3
		ORDER BY requested_at, id
	`, ownerUserID, since.UTC(), until.UTC())
	if err != nil {
		return nil, fmt.Errorf("list owner handoff usage: %w", err)
	}
	defer rows.Close()
	out := make([]sessionports.HandoffUsageRow, 0)
	for rows.Next() {
		var row sessionports.HandoffUsageRow
		if err := rows.Scan(&row.TriggerKind, &row.State, &row.EndMode, &row.RequestedAt, &row.DoneAt,
			&row.DepositedAt, &row.WakeAttempted); err != nil {
			return nil, fmt.Errorf("scan owner handoff usage: %w", err)
		}
		row.RequestedAt = row.RequestedAt.UTC()
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate owner handoff usage: %w", err)
	}
	return out, nil
}

// ListOwnerUsageAccounts lists the owner's tool accounts with the last minute
// of activity recorded on each, nil when it never worked.
func (r *SessionRepo) ListOwnerUsageAccounts(ctx context.Context, ownerUserID int64, now time.Time) ([]sessionports.UsageAccountRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT ta.id, ta.provider, ta.label, ta.type,
		       COALESCE(ta.billing_tier, ''), COALESCE(ta.billing_tier_override, ''),
		       (SELECT MAX(am.minute)
		          FROM activity_minutes am
		          JOIN sessions s ON s.id = am.session_id
		         WHERE s.tool_account_id = ta.id),
		       COALESCE((SELECT SUM(am.working_seconds)
		                   FROM activity_minutes am
		                   JOIN sessions s ON s.id = am.session_id
		                  WHERE s.tool_account_id = ta.id
		                    AND am.minute >= $2 AND am.minute <= $3), 0)::bigint
		FROM tool_accounts ta
		WHERE ta.owner_user_id = $1
		ORDER BY ta.id
	`, ownerUserID, now.UTC().Add(-7*24*time.Hour), now.UTC())
	if err != nil {
		return nil, fmt.Errorf("list owner usage accounts: %w", err)
	}
	defer rows.Close()
	out := make([]sessionports.UsageAccountRow, 0)
	for rows.Next() {
		var row sessionports.UsageAccountRow
		if err := rows.Scan(&row.ID, &row.Provider, &row.Label, &row.Type, &row.BillingTier, &row.BillingTierOverride, &row.LastActivityAt, &row.ActiveSeconds7d); err != nil {
			return nil, fmt.Errorf("scan owner usage account: %w", err)
		}
		if row.LastActivityAt != nil {
			t := row.LastActivityAt.UTC()
			row.LastActivityAt = &t
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate owner usage accounts: %w", err)
	}
	return out, nil
}
