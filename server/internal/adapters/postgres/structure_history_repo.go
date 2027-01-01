package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *StructureRepo) ListStructureHistory(ctx context.Context, ownerUserID, structureID int64) ([]domain.StructureHistoryEntry, error) {
	var history []domain.StructureHistoryEntry
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var version domain.StructureVersion
		var reason, keyID *string
		var author domain.StructureAuthor
		if err := rows.Scan(&version.Number, &reason, &keyID, &version.CreatedAt, &version.ValidatedAt,
			&version.AuthorSessionID, &author.SessionCode, &author.Role, &author.Agent); err != nil {
			return err
		}
		entry := domain.StructureHistoryEntry{
			Number: version.Number, State: version.State(), CreatedAt: version.CreatedAt, ValidatedAt: version.ValidatedAt,
		}
		var err error
		if entry.Reason, err = r.crypto.readOptionalContentText(domain.OwnerContentScope("structure_versions", "reason", ownerUserID), keyID, reason); err != nil {
			return fmt.Errorf("open structure_versions.reason: %w", err)
		}
		if version.AuthorSessionID != nil {
			author.SessionID = *version.AuthorSessionID
			entry.Author = &author
		}
		history = append(history, entry)
		return nil
	}, `
		SELECT v.number, v.reason, v.content_key_id, v.created_at, v.validated_at, v.author_session_id,
		       COALESCE(s.code, ''), COALESCE(s.role, ''), COALESCE(a.name || COALESCE('@' || m.name, ''), '')
		FROM structure_versions v
		JOIN structures st ON st.id = v.structure_id
		LEFT JOIN sessions s ON s.id = v.author_session_id
		LEFT JOIN agents a ON a.id = s.agent_id
		LEFT JOIN machines m ON m.id = a.machine_id
		WHERE st.owner_user_id = $1 AND st.id = $2
		ORDER BY v.number DESC
	`, ownerUserID, structureID); err != nil {
		return nil, fmt.Errorf("read the history of structure %d: %w", structureID, err)
	}
	if len(history) == 0 {
		return nil, fmt.Errorf("history of structure %d: %w", structureID, domain.ErrNotFound)
	}
	return history, nil
}
