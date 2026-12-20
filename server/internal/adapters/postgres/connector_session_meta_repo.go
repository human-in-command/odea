package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/ports"
)

var _ ports.ConnectorSessionMetaRepository = (*SessionRepo)(nil)

func (r *SessionRepo) ListConnectorSessionMeta(ctx context.Context, sessionIDs []int64) ([]ports.ConnectorSessionMeta, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT s.id, COALESCE(sd.deliverer, s.deliverer), sm.measured_at
			FROM sessions s
			LEFT JOIN session_deliverers sd ON sd.session_id = s.id
			LEFT JOIN session_metrics sm ON sm.session_id = s.id
			WHERE s.id = ANY($1::bigint[])
		`, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("list connector session meta: %w", err)
	}
	defer rows.Close()
	var out []ports.ConnectorSessionMeta
	for rows.Next() {
		var m ports.ConnectorSessionMeta
		if rows.Scan(&m.SessionID, &m.Deliverer, &m.MeasuredAt) == nil {
			out = append(out, m)
		}
	}
	return out, nil
}
