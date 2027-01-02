package postgres

import (
	"context"
	"fmt"
	"strings"

	"odea/server/internal/domain"
)

func (r *SessionRepo) SetSessionToolVersionMajor(ctx context.Context, sessionID int64, installationID *int64, major string) error {
	cleanMajor := strings.TrimSpace(major)
	if cleanMajor == "" {
		return nil
	}
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE sessions s
		SET tool_version_major = $2,
		    tool_version = COALESCE(
		        (SELECT im.version
		         FROM installation_majors im
		         WHERE im.installation_id = COALESCE($3::bigint, s.installation_id)
		           AND im.version_major = $2
		         LIMIT 1),
		        s.tool_version
		    )
		WHERE s.id = $1
	`, sessionID, cleanMajor, installationID)
	if err != nil {
		return fmt.Errorf("set tool_version_major for session %d: %w", sessionID, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
