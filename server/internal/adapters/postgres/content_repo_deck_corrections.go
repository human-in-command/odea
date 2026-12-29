package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
)

func (r *ContentRepo) ListDeckHumanEdits(ctx context.Context, deckID int64, humanAgentIDs []int64) ([]domain.HumanEdit, error) {
	if len(humanAgentIDs) == 0 {
		return nil, nil
	}
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT v.block_id, v.version, v.at, b.thread_id,
		       v.content, v.caption, v.content_key_id,
		       p.content, p.caption, p.content_key_id,
		       b.content, b.caption, b.content_key_id
		FROM block_versions v
		JOIN blocks b ON b.id = v.block_id
		LEFT JOIN LATERAL (
			SELECT content, caption, content_key_id FROM block_versions
			WHERE block_id = v.block_id AND version < v.version AND operation IN ('add', 'edit')
			ORDER BY version DESC
			LIMIT 1
		) p ON true
		WHERE b.deck_id = $1 AND b.archived_at IS NULL
		  AND v.operation = 'edit' AND v.proposal_id IS NULL AND v.by_session IS NULL
		  AND v.by_agent = ANY($2::bigint[])
		ORDER BY v.block_id, v.version
	`, deckID, humanAgentIDs)
	if err != nil {
		return nil, fmt.Errorf("list the human edits of deck %d: %w", deckID, err)
	}
	defer rows.Close()
	var edits []domain.HumanEdit
	for rows.Next() {
		var (
			e                                   domain.HumanEdit
			threadID                            int64
			versionKey, previousKey, currentKey *string
		)
		if err := rows.Scan(&e.BlockID, &e.Version, &e.At, &threadID,
			&e.Content, &e.Caption, &versionKey,
			&e.PreviousContent, &e.PreviousCaption, &previousKey,
			&e.CurrentContent, &e.CurrentCaption, &currentKey,
		); err != nil {
			return nil, fmt.Errorf("scan a human edit of deck %d: %w", deckID, err)
		}
		for _, sealed := range []struct {
			table, column string
			keyID         *string
			value         **string
		}{
			{"block_versions", "content", versionKey, &e.Content},
			{"block_versions", "caption", versionKey, &e.Caption},
			{"block_versions", "content", previousKey, &e.PreviousContent},
			{"block_versions", "caption", previousKey, &e.PreviousCaption},
			{"blocks", "content", currentKey, &e.CurrentContent},
			{"blocks", "caption", currentKey, &e.CurrentCaption},
		} {
			if *sealed.value, err = r.crypto.openOptText(sealed.table, sealed.column, threadID, sealed.keyID, *sealed.value); err != nil {
				return nil, fmt.Errorf("decrypt the %s of block %d: %w", sealed.column, e.BlockID, err)
			}
		}
		edits = append(edits, e)
	}
	return edits, rows.Err()
}
