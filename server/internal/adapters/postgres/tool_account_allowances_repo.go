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
		SELECT id, tool_account_id, kind, payer, measure_origin,
		       used_share, used_unit, renews_at,
		       remaining_amount, COALESCE(currency, ''), expires_at,
		       available_slots, max_slots, measured_at
		FROM tool_account_allowances
		WHERE tool_account_id = ANY($1)
		ORDER BY tool_account_id ASC, id ASC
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
			usedUnit  *string
		)
		if err := rows.Scan(
			&allowance.ID, &allowance.ToolAccountID, &kind, &payer, &origin,
			&allowance.UsedShare, &usedUnit, &allowance.RenewsAt,
			&allowance.RemainingAmount, &allowance.Currency, &allowance.ExpiresAt,
			&allowance.AvailableSlots, &allowance.MaxSlots, &allowance.MeasuredAt,
		); err != nil {
			return nil, fmt.Errorf("scan tool account allowance: %w", err)
		}
		allowance.Kind = domain.AllowanceKind(kind)
		allowance.Payer = domain.AllowancePayer(payer)
		allowance.MeasureOrigin = domain.AllowanceMeasureOrigin(origin)
		if usedUnit != nil && strings.TrimSpace(*usedUnit) != "" {
			unit := domain.AllowancePlanUnit(*usedUnit)
			allowance.UsedUnit = &unit
		}
		out[allowance.ToolAccountID] = append(out[allowance.ToolAccountID], allowance)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tool account allowances: %w", err)
	}
	return out, nil
}

func (r *OrchestrationRepo) ReplaceToolAccountAllowances(ctx context.Context, accountID int64, allowances []domain.SubscriptionAllowance) error {
	querier := QuerierFromContext(ctx, r.pool)
	if _, err := querier.Exec(ctx, `DELETE FROM tool_account_allowances WHERE tool_account_id = $1`, accountID); err != nil {
		return fmt.Errorf("delete tool account allowances %d: %w", accountID, err)
	}
	now := time.Now().UTC()
	for _, allowance := range allowances {
		var usedUnit *string
		if allowance.UsedUnit != nil && strings.TrimSpace(string(*allowance.UsedUnit)) != "" {
			unit := string(*allowance.UsedUnit)
			usedUnit = &unit
		}
		var currency *string
		if curr := strings.TrimSpace(allowance.Currency); curr != "" {
			currency = &curr
		}
		if _, err := querier.Exec(ctx, `
			INSERT INTO tool_account_allowances (
				tool_account_id, kind, payer, measure_origin,
				used_share, used_unit, renews_at,
				remaining_amount, currency, expires_at,
				available_slots, max_slots, measured_at, updated_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		`, accountID, string(allowance.Kind), string(allowance.Payer), string(allowance.MeasureOrigin),
			allowance.UsedShare, usedUnit, allowance.RenewsAt,
			allowance.RemainingAmount, currency, allowance.ExpiresAt,
			allowance.AvailableSlots, allowance.MaxSlots, allowance.MeasuredAt, now); err != nil {
			return fmt.Errorf("insert tool account allowance %d: %w", accountID, err)
		}
	}
	return nil
}

func (r *OrchestrationRepo) ListToolAccountAllowances(ctx context.Context, accountID int64) ([]domain.SubscriptionAllowance, error) {
	querier := QuerierFromContext(ctx, r.pool)
	byID, err := loadAllowancesByAccountIDs(ctx, querier, []int64{accountID})
	if err != nil {
		return nil, err
	}
	return byID[accountID], nil
}
