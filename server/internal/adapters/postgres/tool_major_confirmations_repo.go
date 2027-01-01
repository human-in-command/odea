package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
)

const installationMajorJoinSQL = `LEFT JOIN tool_major_confirmations c
		  ON c.machine_id = i.machine_id AND c.tool = i.tool AND c.version_major = i.version_major`

func (r *OrchestrationRepo) RecordMajorConfirmation(ctx context.Context, conf domain.MajorConfirmation) error {
	_, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		INSERT INTO tool_major_confirmations (machine_id, tool, version_major, confirmed_by, confirmed_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (machine_id, tool, version_major) DO NOTHING
	`, conf.MachineID, conf.Tool, conf.VersionMajor, conf.ConfirmedBy, conf.ConfirmedAt)
	if err != nil {
		return fmt.Errorf("record major confirmation of %q on machine %d: %w", conf.Tool, conf.MachineID, err)
	}
	return nil
}
