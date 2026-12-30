package postgres

import (
	"context"
	"fmt"
	"sort"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIDataMarksRepository = (*UIRepo)(nil)

func (r *UIRepo) LoadAccountMarks(ctx context.Context, ownerUserID int64) (map[int64]uiports.AccountMarks, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT tac.tool_account_id, tac.kind, tac.state
		FROM tool_account_choices tac
		JOIN tool_accounts ta ON ta.id = tac.tool_account_id
		WHERE tac.kind IN ('zdr', 'supervised') AND ta.owner_user_id = $1
	`, ownerUserID)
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
		applyAccountMark(&m, kind, state)
		out[id] = m
	}
	return out, rows.Err()
}

func applyAccountMark(marks *uiports.AccountMarks, kind, state string) {
	yes := state == domain.ChoiceStateConfirmed
	switch {
	case state == "":
	case kind == "supervised":
		marks.Supervised = yes
	case yes:
		marks.ZDR = domain.ZDRMarkYes
	default:
		marks.ZDR = domain.ZDRMarkNo
	}
}

func (r *UIRepo) ToolAccountOwnedExists(ctx context.Context, accountID, ownerUserID int64) (bool, error) {
	var exists bool
	if err := r.q(ctx).QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM tool_accounts WHERE id = $1 AND owner_user_id = $2)`, accountID, ownerUserID).Scan(&exists); err != nil {
		return false, fmt.Errorf("lookup tool account: %w", err)
	}
	return exists, nil
}

func (r *UIRepo) ApplyToolAccountMarks(ctx context.Context, accountID int64, states map[string]string, now time.Time, decidedBy string) error {
	kinds := make([]string, 0, len(states))
	for kind := range states {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	err := NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		q := r.q(txCtx)
		for _, kind := range kinds {
			state := states[kind]
			if state == "" {
				if _, err := q.Exec(txCtx, `DELETE FROM tool_account_choices WHERE tool_account_id = $1 AND kind = $2`, accountID, kind); err != nil {
					return err
				}
				continue
			}
			if _, err := q.Exec(txCtx, `
				INSERT INTO tool_account_choices (tool_account_id, kind, state, decided_at, decided_by)
				VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (tool_account_id, kind)
				DO UPDATE SET state = EXCLUDED.state, decided_at = EXCLUDED.decided_at, decided_by = EXCLUDED.decided_by
			`, accountID, kind, state, now, decidedBy); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("set subscription marks: %w", err)
	}
	return nil
}
