package postgres

import (
	"context"
	"fmt"

	sessionports "odea/server/internal/ports/session"
)

var _ sessionports.ConnectorSessionMetaRepository = (*SessionRepo)(nil)

func (r *SessionRepo) ListConnectorSessionMeta(ctx context.Context, sessionIDs []int64) ([]sessionports.ConnectorSessionMeta, error) {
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
	var out []sessionports.ConnectorSessionMeta
	for rows.Next() {
		var m sessionports.ConnectorSessionMeta
		if rows.Scan(&m.SessionID, &m.Deliverer, &m.MeasuredAt) == nil {
			out = append(out, m)
		}
	}
	return out, nil
}

func (r *SessionRepo) ListInstallationsDeclaredModels(ctx context.Context, machineIDs []int64) ([]sessionports.MachineDeclaredModelsRow, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT machine_id, LOWER(tool), COALESCE(capabilities->'models', capabilities->'modeles')
		FROM installations
		WHERE machine_id = ANY($1::bigint[])
		  AND (capabilities->'models' IS NOT NULL OR capabilities->'modeles' IS NOT NULL)
	`, machineIDs)
	if err != nil {
		return nil, fmt.Errorf("list installations declared models: %w", err)
	}
	defer rows.Close()
	var out []sessionports.MachineDeclaredModelsRow
	for rows.Next() {
		var row sessionports.MachineDeclaredModelsRow
		if rows.Scan(&row.MachineID, &row.Tool, &row.ModelsRaw) == nil {
			out = append(out, row)
		}
	}
	return out, nil
}
