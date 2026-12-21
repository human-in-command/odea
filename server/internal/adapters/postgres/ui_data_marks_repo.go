package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIDataMarksRepository = (*UIRepo)(nil)

func (r *UIRepo) LoadAccountMarks(ctx context.Context, ownerUserID int64, all bool) (map[int64]uiports.AccountMarks, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT tac.tool_account_id, tac.kind, tac.state
		FROM tool_account_choices tac
		JOIN tool_accounts ta ON ta.id = tac.tool_account_id
		WHERE tac.kind IN ('zdr', 'supervised') AND ($1::boolean OR ta.owner_user_id = $2)
	`, all, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list subscription marks: %w", err)
	}
	defer rows.Close()
	out := make(map[int64]uiports.AccountMarks)
	for rows.Next() {
		var id int64
		var kind, state string
		if err := rows.Scan(&id, &kind, &state); err != nil {
			return nil, fmt.Errorf("scan subscription mark: %w", err)
		}
		m := out[id]
		yes := state == domain.ChoiceStateConfirmed
		switch {
		case kind == "supervised":
			m.Supervised = yes
		case yes:
			m.ZDR = domain.ZDRMarkYes
		default:
			m.ZDR = domain.ZDRMarkNo
		}
		out[id] = m
	}
	return out, rows.Err()
}

func (r *UIRepo) ToolAccountOwnedExists(ctx context.Context, accountID, ownerUserID int64) (bool, error) {
	var exists bool
	if err := r.q(ctx).QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM tool_accounts WHERE id = $1 AND owner_user_id = $2)`, accountID, ownerUserID).Scan(&exists); err != nil {
		return false, fmt.Errorf("lookup tool account: %w", err)
	}
	return exists, nil
}

func (r *UIRepo) ApplyToolAccountMarks(ctx context.Context, accountID int64, states map[string]string, now time.Time, decidedBy string) error {
	batch := &pgx.Batch{}
	for kind, state := range states {
		if state == "" {
			batch.Queue(`DELETE FROM tool_account_choices WHERE tool_account_id = $1 AND kind = $2`, accountID, kind)
			continue
		}
		batch.Queue(`
			INSERT INTO tool_account_choices (tool_account_id, kind, state, decided_at, decided_by)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (tool_account_id, kind)
			DO UPDATE SET state = EXCLUDED.state, decided_at = EXCLUDED.decided_at, decided_by = EXCLUDED.decided_by
		`, accountID, kind, state, now, decidedBy)
	}
	var err error
	if tx, ok := TxFromContext(ctx); ok {
		err = tx.SendBatch(ctx, batch).Close()
	} else {
		err = r.pool.SendBatch(ctx, batch).Close()
	}
	if err != nil {
		return fmt.Errorf("set subscription marks: %w", err)
	}
	return nil
}
