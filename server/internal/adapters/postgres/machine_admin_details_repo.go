package postgres

import (
	"context"
	"fmt"
	"time"

	machinesports "odea/server/internal/ports/machines"
)

var _ machinesports.AdminDetails = (*MachineRepo)(nil)

func (r *MachineRepo) ListActiveMachineTokens(ctx context.Context, machineIDs []int64) ([]machinesports.AdminMachineTokenRow, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT machine_id, issued_at, issued_via, last_used_at, uses_count, last_ip
			FROM machine_tokens
			WHERE machine_id = ANY($1::bigint[]) AND revoked_at IS NULL
		`, machineIDs)
	if err != nil {
		return nil, fmt.Errorf("list active machine tokens: %w", err)
	}
	defer rows.Close()
	var out []machinesports.AdminMachineTokenRow
	for rows.Next() {
		var row machinesports.AdminMachineTokenRow
		if rows.Scan(&row.MachineID, &row.IssuedAt, &row.IssuedVia, &row.LastUsedAt, &row.UsesCount, &row.LastIP) == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *MachineRepo) ListMergedIntoNames(ctx context.Context, machineIDs []int64) (map[int64]string, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT m.id, target.name
			FROM machines m
			JOIN machines target ON target.id = m.merged_into_machine_id
			WHERE m.id = ANY($1::bigint[])
		`, machineIDs)
	if err != nil {
		return nil, fmt.Errorf("list merged machines: %w", err)
	}
	defer rows.Close()
	out := make(map[int64]string)
	for rows.Next() {
		var id int64
		var name string
		if rows.Scan(&id, &name) == nil {
			out[id] = name
		}
	}
	return out, nil
}

func (r *MachineRepo) ListMachineAgentIdentities(ctx context.Context, machineIDs []int64, pulseCutoff time.Time) ([]machinesports.AdminMachineIdentityRow, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT a.machine_id, a.name, a.agent_type, COALESCE(NULLIF(a.repo, ''), 'aucun'),
			       COUNT(s.id) FILTER (WHERE s.ended_at IS NULL) AS sessions_open,
			       COUNT(s.id) FILTER (WHERE s.ended_at IS NULL AND s.last_seen_at >= $2) AS sessions_listening,
			       MAX(s.last_seen_at) AS last_seen_at
			FROM agents a
			LEFT JOIN sessions s ON s.agent_id = a.id
			WHERE a.machine_id = ANY($1::bigint[])
			  AND a.agent_type NOT IN ('human', 'humain')
			GROUP BY a.id, a.machine_id, a.name, a.agent_type, a.repo
			ORDER BY a.machine_id ASC, a.repo ASC, a.name ASC
		`, machineIDs, pulseCutoff)
	if err != nil {
		return nil, fmt.Errorf("list machine agent identities: %w", err)
	}
	defer rows.Close()
	var out []machinesports.AdminMachineIdentityRow
	for rows.Next() {
		var row machinesports.AdminMachineIdentityRow
		if rows.Scan(&row.MachineID, &row.Name, &row.AgentType, &row.Repo, &row.SessionsOpen, &row.SessionsListening, &row.LastSeenAt) == nil {
			out = append(out, row)
		}
	}
	return out, nil
}
