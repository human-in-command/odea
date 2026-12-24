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

func (r *ContentRepo) LockDeckAttachmentForSection(ctx context.Context, deckID, threadID int64) (contentports.LockedBlockDeck, error) {
	q := QuerierFromContext(ctx, r.pool)
	out := contentports.LockedBlockDeck{DeckID: deckID}
	err := q.QueryRow(ctx, `
		SELECT d.thread_id, dt.is_origin, dt.access_mode, d.owner_agent
		FROM decks d
		JOIN deck_threads dt ON dt.deck_id = d.id AND dt.thread_id = $2
		WHERE d.id = $1
		FOR SHARE OF dt
	`, deckID, threadID).Scan(&out.OriginID, &out.IsOrigin, &out.AccessMode, &out.OwnerAgent)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, domain.ErrNotFound
		}
		return out, fmt.Errorf("lock deck attachment for section: %w", err)
	}
	return out, nil
}

func (r *ContentRepo) GetDeckMaxBlockPosition(ctx context.Context, deckID int64) (int, error) {
	q := QuerierFromContext(ctx, r.pool)
	var maxPos int
	if err := q.QueryRow(ctx, `SELECT COALESCE(MAX(position), 0) FROM blocks WHERE deck_id = $1`, deckID).Scan(&maxPos); err != nil {
		return 0, fmt.Errorf("max block position: %w", err)
	}
	return maxPos, nil
}

func (r *ContentRepo) GetDeckPanelMaxPositionAfter(ctx context.Context, deckID, afterBlockID int64) (int, error) {
	q := QuerierFromContext(ctx, r.pool)
	var afterPos int
	// after the whole panel that holds this block
	err := q.QueryRow(ctx, `
		SELECT (SELECT MAX(p.position) FROM blocks p
			WHERE p.deck_id = b.deck_id AND COALESCE(p.panel_id, p.id) = COALESCE(b.panel_id, b.id))
		FROM blocks b WHERE b.id = $1 AND b.deck_id = $2
	`, afterBlockID, deckID).Scan(&afterPos)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, domain.ErrNotFound
		}
		return 0, fmt.Errorf("lookup after block: %w", err)
	}
	return afterPos, nil
}

func (r *ContentRepo) ShiftDeckBlocksForSection(ctx context.Context, deckID int64, fromPosition int) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		UPDATE blocks SET position = position + 1 WHERE deck_id = $1 AND position >= $2
	`, deckID, fromPosition); err != nil {
		return fmt.Errorf("shift blocks for section: %w", err)
	}
	return nil
}

func (r *ContentRepo) InsertSectionBlock(ctx context.Context, deckID, originThreadID int64, pos int, content string, humanAgentID int64, now time.Time) (int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var blockID int64
	if err := q.QueryRow(ctx, `
		INSERT INTO blocks (deck_id, thread_id, position, type, content, status, version, created_by, created_at, owner_agent, updated_by, updated_at, round)
		VALUES ($1, $2, $3, 'section', $4, NULL, 1, $5, $6, $5, $5, $6, (SELECT round FROM decks WHERE id = $1))
		RETURNING id
	`, deckID, originThreadID, pos, content, humanAgentID, now).Scan(&blockID); err != nil {
		return 0, fmt.Errorf("insert section block: %w", err)
	}
	return blockID, nil
}

func (r *ContentRepo) InsertSectionBlockVersion(ctx context.Context, blockID int64, content string, pos int, humanAgentID int64, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		INSERT INTO block_versions (block_id, version, operation, content, position, archived, status, by_agent, at, round)
		VALUES ($1, 1, 'add', $2, $3, FALSE, NULL, $4, $5,
			(SELECT d.round FROM blocks b JOIN decks d ON d.id = b.deck_id WHERE b.id = $1))
	`, blockID, content, pos, humanAgentID, now); err != nil {
		return fmt.Errorf("insert section version: %w", err)
	}
	return nil
}

func (r *ContentRepo) LockDeckAttachmentForFile(ctx context.Context, deckID, threadID int64) (contentports.LockedBlockDeck, error) {
	q := QuerierFromContext(ctx, r.pool)
	out := contentports.LockedBlockDeck{DeckID: deckID}
	// Lock deck_threads first (canonical lock order: deck_threads -> decks).
	err := q.QueryRow(ctx, `
		SELECT d.thread_id, dt.is_origin, dt.access_mode, d.owner_agent
		FROM deck_threads dt
		JOIN decks d ON d.id = dt.deck_id
		WHERE dt.deck_id = $1 AND dt.thread_id = $2
		FOR SHARE OF dt
	`, deckID, threadID).Scan(&out.OriginID, &out.IsOrigin, &out.AccessMode, &out.OwnerAgent)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, domain.ErrNotFound
		}
		return out, fmt.Errorf("lock deck attachment for file: %w", err)
	}
	return out, nil
}

func (r *ContentRepo) LockDeckForFile(ctx context.Context, deckID int64) (string, int, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		deckState string
		deckRound int
	)
	if err := q.QueryRow(ctx, `
		SELECT state, round
		FROM decks
		WHERE id = $1
		FOR UPDATE
	`, deckID).Scan(&deckState, &deckRound); err != nil {
		return "", 0, fmt.Errorf("lock deck for file: %w", err)
	}
	return deckState, deckRound, nil
}

func (r *ContentRepo) AdvanceDeckRoundForFile(ctx context.Context, deckID int64, round int) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		UPDATE decks SET round = $1, state = 'draft' WHERE id = $2
	`, round, deckID); err != nil {
		return fmt.Errorf("advance deck round for file: %w", err)
	}
	return nil
}

func (r *ContentRepo) ShiftDeckBlocksForFile(ctx context.Context, deckID int64, fromPosition int) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		UPDATE blocks SET position = position + 1 WHERE deck_id = $1 AND position >= $2
	`, deckID, fromPosition); err != nil {
		return fmt.Errorf("shift blocks for file: %w", err)
	}
	return nil
}

func (r *ContentRepo) InsertAttachmentBlock(ctx context.Context, in contentports.InsertAttachmentBlockParams) (int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var blockID int64
	if err := q.QueryRow(ctx, `
		INSERT INTO blocks (
			deck_id, thread_id, position, round, type, attachment_id, caption, status, version,
			created_by, created_session, created_at, owner_agent, updated_by, updated_session, updated_at, choices, beside, panel_id
		)
		VALUES ($1, $2, $3, $4, 'attachment', $5, $6, $7, 1, $8, $9, $10, $8, $8, $9, $10, $11, $12, $13)
		RETURNING id
	`, in.DeckID, in.OriginThreadID, in.Position, in.Round, in.AttachmentID, in.Caption, in.Status, in.AgentID, in.SessionID, in.Now, in.StoredChoices, in.Beside, in.PanelID).Scan(&blockID); err != nil {
		return 0, fmt.Errorf("insert attachment block: %w", err)
	}
	return blockID, nil
}

func (r *ContentRepo) InsertAttachmentBlockVersion(ctx context.Context, in contentports.InsertAttachmentBlockVersionParams) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		INSERT INTO block_versions (block_id, version, round, operation, attachment_id, caption, position, archived, status, by_agent, by_session, at)
		VALUES ($1, 1, $2, 'add', $3, $4, $5, FALSE, $6, $7, $8, $9)
	`, in.BlockID, in.Round, in.AttachmentID, in.Caption, in.Position, in.Status, in.AgentID, in.SessionID, in.Now); err != nil {
		return fmt.Errorf("insert attachment block version: %w", err)
	}
	return nil
}
