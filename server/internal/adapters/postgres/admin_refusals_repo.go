package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	authports "odea/server/internal/ports/auth"
)

var _ authports.AdminRefusals = (*AuthRepo)(nil)

func (r *AuthRepo) ListAuthRefusals(ctx context.Context, limit, offset int) ([]authports.AuthRefusalRow, int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var total int64
	if err := q.QueryRow(ctx, `SELECT COUNT(*) FROM auth_refusals`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count auth refusals: %w", err)
	}
	rows, err := q.Query(ctx, `
			SELECT reason, subject, source_ip, first_at, last_at, count
			FROM auth_refusals
			ORDER BY last_at DESC
			LIMIT $1 OFFSET $2
		`, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("query auth refusals: %w", err)
	}
	defer rows.Close()
	var out []authports.AuthRefusalRow
	for rows.Next() {
		var row authports.AuthRefusalRow
		if err := rows.Scan(&row.Reason, &row.Subject, &row.SourceIP, &row.FirstAt, &row.LastAt, &row.Count); err != nil {
			return nil, 0, fmt.Errorf("scan auth refusal: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate auth refusals: %w", err)
	}
	return out, total, nil
}

// writeRefusalQuery builds the WHERE clause of the refused writes read, its arguments and
// the arguments with the page bounds appended.
func writeRefusalQuery(f authports.WriteRefusalFilter, limit, offset int) (string, []any, []any) {
	where := []string{"1=1"}
	args := make([]any, 0, 4)
	if f.Code != "" {
		args = append(args, f.Code)
		where = append(where, fmt.Sprintf("code = $%d", len(args)))
	}
	if f.Since != nil {
		args = append(args, *f.Since)
		where = append(where, fmt.Sprintf("at >= $%d", len(args)))
	}
	whereClause := strings.Join(where, " AND ")
	queryArgs := append(append([]any{}, args...), limit, offset)
	return whereClause, args, queryArgs
}

func (r *AuthRepo) ListWriteRefusals(ctx context.Context, f authports.WriteRefusalFilter, limit, offset int) ([]authports.WriteRefusalRow, int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	whereClause, args, queryArgs := writeRefusalQuery(f, limit, offset)
	var total int64
	if err := q.QueryRow(ctx, `SELECT COUNT(*) FROM write_refusals WHERE `+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count write refusals: %w", err)
	}
	rows, err := q.Query(ctx, fmt.Sprintf(`
			SELECT id, at, session_id, agent_id, thread_id, operation, status, code, user_agent
			FROM write_refusals
			WHERE %s
			ORDER BY at DESC, id DESC
			LIMIT $%d OFFSET $%d
		`, whereClause, len(args)+1, len(args)+2), queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("query write refusals: %w", err)
	}
	defer rows.Close()
	var out []authports.WriteRefusalRow
	for rows.Next() {
		var row authports.WriteRefusalRow
		if err := rows.Scan(&row.ID, &row.At, &row.SessionID, &row.AgentID, &row.ThreadID, &row.Operation, &row.Status, &row.Code, &row.UserAgent); err != nil {
			return nil, 0, fmt.Errorf("scan write refusal: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate write refusals: %w", err)
	}
	return out, total, nil
}

func (r *AuthRepo) ProbeWrite(ctx context.Context, now time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO auth_refusals (reason, subject, source_ip, first_at, last_at)
		VALUES ('probe', 'odea-selftest', '-', $1, $1)
		ON CONFLICT (reason, subject, source_ip) DO UPDATE SET last_at = EXCLUDED.last_at
	`, now); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM auth_refusals WHERE reason = 'probe' AND subject = 'odea-selftest' AND source_ip = '-'
	`); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
