package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	machinesports "odea/server/internal/ports/machines"
)

const repoInventorySQL = `
	WITH owned AS (
		SELECT id, name FROM machines WHERE owner_user_id = $1 AND retired_at IS NULL
	)
	SELECT 'machine'::text AS section, row_number() OVER (ORDER BY name, id) AS ord,
	       id AS machine_id, name AS s1, ''::text AS s2, ''::text AS s3, NULL::text AS s4,
	       NULL::timestamptz AS ts1, NULL::timestamptz AS ts2, NULL::jsonb AS doc
	FROM owned
	UNION ALL
	SELECT 'choice', row_number() OVER (ORDER BY ic.decided_at, ic.id),
	       ic.machine_id, ic.kind, ic.key, ic.state, ic.requested_name,
	       ic.decided_at, ic.requested_at, NULL::jsonb
	FROM inventory_choices ic
	JOIN owned o ON o.id = ic.machine_id
	UNION ALL
	SELECT 'ignored', row_number() OVER (),
	       ig.machine_id, ig.key, '', '', NULL::text,
	       NULL::timestamptz, NULL::timestamptz, NULL::jsonb
	FROM ignored_repositories ig
	JOIN owned o ON o.id = ig.machine_id
	UNION ALL
	SELECT 'installation', row_number() OVER (ORDER BY i.tool),
	       i.machine_id, i.tool, '', '', NULL::text,
	       i.measured_at, NULL::timestamptz, i.capabilities
	FROM installations i
	JOIN owned o ON o.id = i.machine_id
	ORDER BY section, ord`

func (r *MachineRepo) LoadRepoInventory(ctx context.Context, ownerUserID int64) (machinesports.RepoInventorySnapshot, error) {
	var out machinesports.RepoInventorySnapshot
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, repoInventorySQL, ownerUserID)
	if err != nil {
		return out, fmt.Errorf("load repository inventory: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := appendRepoInventoryRow(rows, &out); err != nil {
			return machinesports.RepoInventorySnapshot{}, fmt.Errorf("scan repository inventory: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return machinesports.RepoInventorySnapshot{}, fmt.Errorf("iterate repository inventory: %w", err)
	}
	return out, nil
}

func appendRepoInventoryRow(rows pgx.Rows, out *machinesports.RepoInventorySnapshot) error {
	var (
		section    string
		ord        int64
		machineID  int64
		s1, s2, s3 string
		s4         *string
		ts1, ts2   *time.Time
		doc        []byte
	)
	if err := rows.Scan(&section, &ord, &machineID, &s1, &s2, &s3, &s4, &ts1, &ts2, &doc); err != nil {
		return err
	}
	switch section {
	case "machine":
		out.Machines = append(out.Machines, machinesports.OwnedMachineNameRow{ID: machineID, Name: s1})
	case "choice":
		out.Choices = append(out.Choices, machinesports.RepoApprovalInventoryChoiceRow{
			MachineID: machineID, Kind: s1, Key: s2, State: s3, RequestedName: s4, DecidedAt: derefTime(ts1), RequestedAt: ts2,
		})
	case "ignored":
		out.Ignored = append(out.Ignored, machinesports.MachineIgnoredRepoRow{MachineID: machineID, Key: s1})
	case "installation":
		out.Installations = append(out.Installations, machinesports.MachineInstallationCapsRow{
			MachineID: machineID, Tool: s1, Capabilities: doc, MeasuredAt: ts1,
		})
	}
	return nil
}
