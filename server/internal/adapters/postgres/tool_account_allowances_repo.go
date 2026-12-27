package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
)

func loadAllowancesByAccountIDs(ctx context.Context, querier Querier, accountIDs []int64) (map[int64][]domain.SubscriptionAllowance, error) {
	out := make(map[int64][]domain.SubscriptionAllowance)
	if len(accountIDs) == 0 {
		return out, nil
	}
	rows, err := querier.Query(ctx, `
		SELECT id, tool_account_id, quota_key, kind, payer, measure_origin,
		       remaining_amount, COALESCE(currency, ''), expires_at
		FROM tool_account_allowances
		WHERE tool_account_id = ANY($1)
		ORDER BY tool_account_id ASC, quota_key ASC, id ASC
	`, accountIDs)
	if err != nil {
		return nil, fmt.Errorf("list tool account allowances: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			allowance domain.SubscriptionAllowance
			kind      string
			payer     string
			origin    string
		)
		if err := rows.Scan(
			&allowance.ID, &allowance.ToolAccountID, &allowance.QuotaKey, &kind, &payer, &origin,
			&allowance.RemainingAmount, &allowance.Currency, &allowance.ExpiresAt,
		); err != nil {
			return nil, fmt.Errorf("scan tool account allowance: %w", err)
		}
		allowance.QuotaKey = domain.NormalizeAllowanceQuotaKey(allowance.QuotaKey)
		allowance.Kind = domain.AllowanceKind(kind)
		allowance.Payer = domain.AllowancePayer(payer)
		allowance.MeasureOrigin = domain.AllowanceMeasureOrigin(origin)
		out[allowance.ToolAccountID] = append(out[allowance.ToolAccountID], allowance)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tool account allowances: %w", err)
	}
	return out, nil
}

func (r *OrchestrationRepo) ReplaceToolAccountAllowances(ctx context.Context, accountID int64, allowances []domain.SubscriptionAllowance) error {
	tx, inTx := TxFromContext(ctx)
	if !inTx {
		return fmt.Errorf("replace tool account allowances %d: transaction required", accountID)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM tool_account_allowances WHERE tool_account_id = $1`, accountID); err != nil {
		return fmt.Errorf("delete tool account allowances %d: %w", accountID, err)
	}
	now := time.Now().UTC()
	for _, allowance := range allowances {
		quotaKey := domain.NormalizeAllowanceQuotaKey(allowance.QuotaKey)
		var currency *string
		if curr := strings.TrimSpace(allowance.Currency); curr != "" {
			currency = &curr
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO tool_account_allowances (
				tool_account_id, quota_key, kind, payer, measure_origin,
				remaining_amount, currency, expires_at, updated_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		`, accountID, quotaKey, string(allowance.Kind), string(allowance.Payer), string(allowance.MeasureOrigin),
			allowance.RemainingAmount, currency, allowance.ExpiresAt, now); err != nil {
			return fmt.Errorf("insert tool account allowance %d: %w", accountID, err)
		}
	}
	return nil
}
