package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

func (r *ContentRepo) LockBlockDeckAttachment(ctx context.Context, threadID, blockID int64) (contentports.LockedBlockDeck, error) {
	q := QuerierFromContext(ctx, r.pool)
	var out contentports.LockedBlockDeck
	err := q.QueryRow(ctx, `
		SELECT dt.deck_id, d.thread_id, dt.is_origin, dt.access_mode, d.owner_agent
		FROM blocks b
		JOIN decks d ON d.id = b.deck_id
		JOIN deck_threads dt ON dt.deck_id = b.deck_id AND dt.thread_id = $2
		WHERE b.id = $1
		FOR SHARE OF dt
	`, blockID, threadID).Scan(&out.DeckID, &out.OriginID, &out.IsOrigin, &out.AccessMode, &out.OwnerAgent)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, domain.ErrNotFound
		}
		return out, fmt.Errorf("lock deck attachment for move: %w", err)
	}
	return out, nil
}

func (r *ContentRepo) LoadBlockForMove(ctx context.Context, blockID int64) (contentports.BlockMoveTarget, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		out      contentports.BlockMoveTarget
		threadID int64
		keyID    *string
	)
	err := q.QueryRow(ctx, `
		SELECT b.type, b.version, b.archived_at, d.archived_at,
		       b.content, b.attachment_id, b.caption, b.status,
		       b.thread_id, b.content_key_id
		FROM blocks b
		JOIN decks d ON d.id = b.deck_id
		WHERE b.id = $1
		FOR UPDATE OF b
	`, blockID).Scan(&out.BlkType, &out.BlkVer, &out.BlkArchived, &out.DeckArchived,
		&out.BlkContent, &out.BlkAttID, &out.BlkCaption, &out.BlkStatus, &threadID, &keyID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, domain.ErrNotFound
		}
		return out, fmt.Errorf("load block for move: %w", err)
	}
	if out.BlkContent, err = r.crypto.openOptText("blocks", "content", threadID, keyID, out.BlkContent); err != nil {
		return out, fmt.Errorf("decrypt block %d content for move: %w", blockID, err)
	}
	if out.BlkCaption, err = r.crypto.openOptText("blocks", "caption", threadID, keyID, out.BlkCaption); err != nil {
		return out, fmt.Errorf("decrypt block %d caption for move: %w", blockID, err)
	}
	return out, nil
}

func (r *ContentRepo) ListDeckBlockOrder(ctx context.Context, deckID int64) ([]contentports.BlockOrderRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT id, COALESCE(panel_id, id), type, archived_at IS NOT NULL
		FROM blocks
		WHERE deck_id = $1
		ORDER BY position ASC, id ASC
	`, deckID)
	if err != nil {
		return nil, fmt.Errorf("list blocks for move: %w", err)
	}
	defer rows.Close()

	ordered := make([]contentports.BlockOrderRow, 0)
	for rows.Next() {
		var row contentports.BlockOrderRow
		if rows.Scan(&row.ID, &row.PanelID, &row.BlkType, &row.Archived) == nil {
			ordered = append(ordered, row)
		}
	}
	return ordered, nil
}

func (r *ContentRepo) UpdateBlockPosition(ctx context.Context, blockID int64, position int) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `UPDATE blocks SET position = $1 WHERE id = $2`, position, blockID); err != nil {
		return fmt.Errorf("update block position: %w", err)
	}
	return nil
}

func (r *ContentRepo) BumpMovedBlockVersion(ctx context.Context, blockID int64, version int, agentID int64, sessionID *int64, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		UPDATE blocks
		SET version = $1, updated_by = $2, updated_session = $3, updated_at = $4
		WHERE id = $5
	`, version, agentID, sessionID, now, blockID); err != nil {
		return fmt.Errorf("bump moved block version: %w", err)
	}
	return nil
}

func (r *ContentRepo) InsertMoveBlockVersion(ctx context.Context, blockID int64, version int, content *string, attID *int64, caption *string, position int, status *string, agentID int64, sessionID *int64, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	threadID, round, err := loadBlockThreadAndRound(ctx, q, blockID)
	if err != nil {
		return err
	}
	verContent, vk1, err := r.crypto.sealOptText("block_versions", "content", threadID, content)
	if err != nil {
		return fmt.Errorf("seal move block version content: %w", err)
	}
	verCaption, vk2, err := r.crypto.sealOptText("block_versions", "caption", threadID, caption)
	if err != nil {
		return fmt.Errorf("seal move block version caption: %w", err)
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO block_versions (block_id, version, operation, content, attachment_id, caption, position, archived, status, by_agent, by_session, at, round, content_key_id)
		VALUES ($1, $2, 'move', $3, $4, $5, $6, FALSE, $7, $8, $9, $10, $11, $12)
	`, blockID, version, verContent, attID, verCaption, position, status, agentID, sessionID, now, round, firstKeyID(vk1, vk2)); err != nil {
		return fmt.Errorf("insert move block version: %w", err)
	}
	return nil
}
