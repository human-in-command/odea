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

func (r *ContentRepo) LockBlockPanel(ctx context.Context, contentID int64) (contentports.BlockPanel, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		p        contentports.BlockPanel
		threadID int64
		keyID    *string
	)
	err := q.QueryRow(ctx, `
		SELECT p.id, p.thread_id, p.status, p.choices, p.content_key_id
		FROM blocks c
		JOIN blocks p ON p.id = c.panel_id
		WHERE c.id = $1
		FOR UPDATE OF p
	`, contentID).Scan(&p.ID, &threadID, &p.Status, &p.ChoicesRaw, &keyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, domain.ErrNotFound
	}
	if err != nil {
		return p, fmt.Errorf("load the panel of block %d: %w", contentID, err)
	}
	if p.ChoicesRaw, err = r.crypto.openOptJSON("blocks", "choices", threadID, keyID, p.ChoicesRaw); err != nil {
		return p, fmt.Errorf("decrypt panel %d choices: %w", p.ID, err)
	}
	return p, nil
}

func (r *ContentRepo) ReopenBlockPanel(ctx context.Context, panelID int64, status *string, agentID int64, sessionID *int64, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		WITH panel AS (
			UPDATE blocks
			SET status = $2, version = version + 1, updated_by = $3, updated_session = $4, updated_at = $5
			WHERE id = $1
			RETURNING id, thread_id, deck_id, version, content, attachment_id, caption, position, status, content_key_id
		)
		SELECT panel.id, panel.thread_id, panel.version, d.round, panel.content, panel.attachment_id, panel.caption, panel.position, panel.status, panel.content_key_id
		FROM panel JOIN decks d ON d.id = panel.deck_id
	`, panelID, status, agentID, sessionID, now)
	if err != nil {
		return fmt.Errorf("ask the decision of panel %d again: %w", panelID, err)
	}
	updated, err := collectPanelUpdatedRows(rows)
	if err != nil {
		return fmt.Errorf("ask the decision of panel %d again: %w", panelID, err)
	}
	if err := r.insertPanelBlockVersions(ctx, q, updated, "status", false, agentID, sessionID, now); err != nil {
		return fmt.Errorf("ask the decision of panel %d again: %w", panelID, err)
	}
	return nil
}

func (r *ContentRepo) ArchivePanelContents(ctx context.Context, panelID, agentID int64, sessionID *int64, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		WITH content AS (
			UPDATE blocks
			SET archived_at = $4, archived_by = $2, version = version + 1, updated_by = $2, updated_session = $3, updated_at = $4
			WHERE panel_id = $1 AND archived_at IS NULL
			RETURNING id, thread_id, deck_id, version, content, attachment_id, caption, position, status, content_key_id
		)
		SELECT c.id, c.thread_id, c.version, d.round, c.content, c.attachment_id, c.caption, c.position, c.status, c.content_key_id
		FROM content c JOIN decks d ON d.id = c.deck_id
	`, panelID, agentID, sessionID, now)
	if err != nil {
		return fmt.Errorf("archive the contents of panel %d: %w", panelID, err)
	}
	updated, err := collectPanelUpdatedRows(rows)
	if err != nil {
		return fmt.Errorf("archive the contents of panel %d: %w", panelID, err)
	}
	if err := r.insertPanelBlockVersions(ctx, q, updated, domain.BlockVersionArchive, true, agentID, sessionID, now); err != nil {
		return fmt.Errorf("archive the contents of panel %d: %w", panelID, err)
	}
	return nil
}

func (r *ContentRepo) RestorePanelContents(ctx context.Context, panelID, agentID int64, sessionID *int64, archivedAt, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		WITH content AS (
			UPDATE blocks
			SET archived_at = NULL, archived_by = NULL, version = version + 1, updated_by = $2, updated_session = $3, updated_at = $4
			WHERE panel_id = $1 AND archived_at = $5
			RETURNING id, thread_id, deck_id, version, content, attachment_id, caption, position, status, content_key_id
		)
		SELECT c.id, c.thread_id, c.version, d.round, c.content, c.attachment_id, c.caption, c.position, c.status, c.content_key_id
		FROM content c JOIN decks d ON d.id = c.deck_id
	`, panelID, agentID, sessionID, now, archivedAt)
	if err != nil {
		return fmt.Errorf("restore the contents of panel %d: %w", panelID, err)
	}
	updated, err := collectPanelUpdatedRows(rows)
	if err != nil {
		return fmt.Errorf("restore the contents of panel %d: %w", panelID, err)
	}
	if err := r.insertPanelBlockVersions(ctx, q, updated, "restore", false, agentID, sessionID, now); err != nil {
		return fmt.Errorf("restore the contents of panel %d: %w", panelID, err)
	}
	return nil
}

func (r *ContentRepo) LockArchivedBlockDeck(ctx context.Context, threadID, blockID int64) (contentports.LockedBlockDeck, error) {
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
		return out, fmt.Errorf("lock deck attachment for archive: %w", err)
	}
	return out, nil
}

func (r *ContentRepo) LoadBlockArchiveState(ctx context.Context, blockID int64) (contentports.BlockArchiveState, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		st       contentports.BlockArchiveState
		threadID int64
		keyID    *string
	)
	err := q.QueryRow(ctx, `
		SELECT b.version, b.position, b.archived_at, d.archived_at,
		       EXISTS (SELECT 1 FROM blocks p WHERE p.id = b.panel_id AND p.archived_at IS NOT NULL),
		       d.round,
		       b.content, b.attachment_id, b.caption, b.status,
		       b.thread_id, b.content_key_id
		FROM blocks b
		JOIN decks d ON d.id = b.deck_id
		WHERE b.id = $1
		FOR UPDATE OF b
	`, blockID).Scan(&st.Version, &st.Position, &st.Archived, &st.DeckArchived, &st.PanelArchived, &st.DeckRound, &st.Content, &st.AttachmentID, &st.Caption, &st.Status, &threadID, &keyID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return st, domain.ErrNotFound
		}
		return st, fmt.Errorf("load block for archive: %w", err)
	}
	if st.Content, err = r.crypto.openOptText("blocks", "content", threadID, keyID, st.Content); err != nil {
		return st, fmt.Errorf("decrypt block %d content for archive: %w", blockID, err)
	}
	if st.Caption, err = r.crypto.openOptText("blocks", "caption", threadID, keyID, st.Caption); err != nil {
		return st, fmt.Errorf("decrypt block %d caption for archive: %w", blockID, err)
	}
	return st, nil
}

func (r *ContentRepo) UpdateBlockArchiveState(ctx context.Context, blockID int64, archivedAt *time.Time, archivedBy *int64, version int, agentID int64, sessionID *int64, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		UPDATE blocks
		SET archived_at = $1, archived_by = $2, version = $3, updated_by = $4, updated_session = $5, updated_at = $6
		WHERE id = $7
	`, archivedAt, archivedBy, version, agentID, sessionID, now, blockID); err != nil {
		return fmt.Errorf("update block archive state: %w", err)
	}
	return nil
}

func (r *ContentRepo) InsertBlockArchiveVersion(ctx context.Context, blockID int64, version, round int, operation string, st contentports.BlockArchiveState, archive bool, agentID int64, sessionID *int64, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	threadID, err := loadBlockThreadID(ctx, q, blockID)
	if err != nil {
		return err
	}
	sealedVer, err := r.crypto.sealBlockVersion(threadID, st.Content, st.Caption)
	if err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO block_versions (block_id, version, round, operation, content, attachment_id, caption, position, archived, status, by_agent, by_session, at, content_key_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
	`, blockID, version, round, operation, sealedVer.content, st.AttachmentID, sealedVer.caption, st.Position, archive, st.Status, agentID, sessionID, now, sealedVer.keyID); err != nil {
		return fmt.Errorf("insert block archive version: %w", err)
	}
	return nil
}

func (r *ContentRepo) LockCorrectionBlockDeck(ctx context.Context, threadID, blockID int64) (contentports.LockedBlockDeck, error) {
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
		return out, fmt.Errorf("lock deck attachment for correction: %w", err)
	}
	return out, nil
}

func (r *ContentRepo) LoadBlockCorrectionState(ctx context.Context, blockID int64) (contentports.BlockCorrectionState, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		st       contentports.BlockCorrectionState
		threadID int64
		keyID    *string
	)
	err := q.QueryRow(ctx, `
		SELECT b.type, b.version, b.position, b.archived_at, d.archived_at,
		       b.content, b.attachment_id, b.caption, b.status,
		       b.thread_id, b.content_key_id
		FROM blocks b
		JOIN decks d ON d.id = b.deck_id
		WHERE b.id = $1
		FOR UPDATE OF b
	`, blockID).Scan(&st.Type, &st.Version, &st.Position, &st.Archived, &st.DeckArchived, &st.Content, &st.AttachmentID, &st.Caption, &st.Status, &threadID, &keyID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return st, domain.ErrNotFound
		}
		return st, fmt.Errorf("load block for correction: %w", err)
	}
	if st.Content, err = r.crypto.openOptText("blocks", "content", threadID, keyID, st.Content); err != nil {
		return st, fmt.Errorf("decrypt block %d content for correction: %w", blockID, err)
	}
	if st.Caption, err = r.crypto.openOptText("blocks", "caption", threadID, keyID, st.Caption); err != nil {
		return st, fmt.Errorf("decrypt block %d caption for correction: %w", blockID, err)
	}
	return st, nil
}

func (r *ContentRepo) InsertAcceptedCorrectionProposal(ctx context.Context, p contentports.BlockCorrectionProposal) (int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	sealedProp, err := r.crypto.sealProposal(p.ThreadID, p.Content, p.Caption, p.Reason, nil)
	if err != nil {
		return 0, fmt.Errorf("seal accepted correction proposal: %w", err)
	}
	var propID int64
	err = q.QueryRow(ctx, `
		INSERT INTO block_proposals (
			block_id, deck_id, thread_id, operation, content, caption, reason,
			version_base, state, by_agent, at, decided_by, decided_at, result_version, content_key_id
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'accepted', $9, $10, $9, $10, $11, $12)
		RETURNING id
	`, p.BlockID, p.DeckID, p.ThreadID, p.Operation, sealedProp.content, sealedProp.caption, sealedProp.reason, p.VersionBase, p.HumanAgentID, p.At, p.VersionBase+1, sealedProp.keyID).Scan(&propID)
	if err != nil {
		return 0, fmt.Errorf("insert accepted correction proposal: %w", err)
	}
	return propID, nil
}

func (r *ContentRepo) ApplyBlockCorrection(ctx context.Context, w contentports.BlockCorrectionWrite) error {
	q := QuerierFromContext(ctx, r.pool)
	sealedBlk, err := r.sealBlockPreservingChoices(ctx, q, w.BlockID, w.Content, w.Caption)
	if err != nil {
		return fmt.Errorf("seal correction for block %d: %w", w.BlockID, err)
	}
	if _, err := q.Exec(ctx, `
		UPDATE blocks
		SET content = $1, caption = $2, choices = $3, content_key_id = $4, search_marks = $5,
		    status = $6, archived_at = $7, archived_by = $8,
		    version = $9, updated_by = $10, updated_session = NULL, updated_at = $11
		WHERE id = $12
	`, sealedBlk.content, sealedBlk.caption, sealedBlk.choices, sealedBlk.keyID, sealedBlk.marks,
		w.Status, w.ArchivedAt, w.ArchivedBy, w.Version, w.HumanAgentID, w.At, w.BlockID); err != nil {
		return fmt.Errorf("apply correction to block: %w", err)
	}
	return nil
}

func (r *ContentRepo) InsertCorrectionBlockVersion(ctx context.Context, v contentports.BlockCorrectionVersion) error {
	q := QuerierFromContext(ctx, r.pool)
	threadID, round, err := loadBlockThreadAndRound(ctx, q, v.BlockID)
	if err != nil {
		return err
	}
	sealedVer, err := r.crypto.sealBlockVersion(threadID, v.Content, v.Caption)
	if err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO block_versions (block_id, version, operation, content, attachment_id, caption, position, archived, status, proposal_id, by_agent, at, round, content_key_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
	`, v.BlockID, v.Version, v.Operation, sealedVer.content, v.AttachmentID, sealedVer.caption, v.Position, v.Archived, v.Status, v.ProposalID, v.HumanAgentID, v.At, round, sealedVer.keyID); err != nil {
		return fmt.Errorf("insert correction block version: %w", err)
	}
	return nil
}

func (r *ContentRepo) LockProposalDeck(ctx context.Context, threadID, proposalID int64) (contentports.LockedBlockDeck, error) {
	q := QuerierFromContext(ctx, r.pool)
	var out contentports.LockedBlockDeck
	err := q.QueryRow(ctx, `
		SELECT dt.deck_id, d.thread_id, dt.is_origin, dt.access_mode, d.owner_agent
		FROM block_proposals p
		JOIN decks d ON d.id = p.deck_id
		JOIN deck_threads dt ON dt.deck_id = p.deck_id AND dt.thread_id = $2
		WHERE p.id = $1
		FOR SHARE OF dt
	`, proposalID, threadID).Scan(&out.DeckID, &out.OriginID, &out.IsOrigin, &out.AccessMode, &out.OwnerAgent)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, domain.ErrNotFound
		}
		return out, fmt.Errorf("lock deck attachment for accept: %w", err)
	}
	return out, nil
}

func (r *ContentRepo) LoadProposalAcceptTarget(ctx context.Context, proposalID int64) (contentports.ProposalAcceptTarget, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		t             contentports.ProposalAcceptTarget
		propKeyID     *string
		blockThreadID int64
		blockKeyID    *string
	)
	err := q.QueryRow(ctx, `
		SELECT p.block_id, p.thread_id, p.operation, p.content, p.caption, p.version_base, p.state, p.content_key_id,
		       b.owner_agent, b.type, b.version, b.position, b.content, b.attachment_id,
		       b.caption, b.status, b.archived_at, d.archived_at, b.thread_id, b.content_key_id
		FROM block_proposals p
		JOIN blocks b ON b.id = p.block_id
		JOIN decks d ON d.id = p.deck_id
		WHERE p.id = $1
		FOR UPDATE OF p, b
	`, proposalID).Scan(
		&t.BlockID, &t.ThreadID, &t.Operation, &t.Content, &t.Caption, &t.VersionBase, &t.State, &propKeyID,
		&t.BlockOwner, &t.BlockType, &t.BlockVersion, &t.BlockPos, &t.BlockContent, &t.BlockAttach,
		&t.BlockCaption, &t.BlockStatus, &t.BlockArchive, &t.DeckArchived, &blockThreadID, &blockKeyID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return t, domain.ErrNotFound
		}
		return t, fmt.Errorf("load proposal for accept: %w", err)
	}
	if t.Content, err = r.crypto.openOptText("block_proposals", "content", t.ThreadID, propKeyID, t.Content); err != nil {
		return t, fmt.Errorf("decrypt proposal %d content: %w", proposalID, err)
	}
	if t.Caption, err = r.crypto.openOptText("block_proposals", "caption", t.ThreadID, propKeyID, t.Caption); err != nil {
		return t, fmt.Errorf("decrypt proposal %d caption: %w", proposalID, err)
	}
	if t.BlockContent, err = r.crypto.openOptText("blocks", "content", blockThreadID, blockKeyID, t.BlockContent); err != nil {
		return t, fmt.Errorf("decrypt block %d content for accept: %w", t.BlockID, err)
	}
	if t.BlockCaption, err = r.crypto.openOptText("blocks", "caption", blockThreadID, blockKeyID, t.BlockCaption); err != nil {
		return t, fmt.Errorf("decrypt block %d caption for accept: %w", t.BlockID, err)
	}
	return t, nil
}

func (r *ContentRepo) ApplyAcceptedProposalToBlock(ctx context.Context, w contentports.AcceptedBlockWrite) error {
	q := QuerierFromContext(ctx, r.pool)
	sealedBlk, err := r.sealBlockPreservingChoices(ctx, q, w.BlockID, w.Content, w.Caption)
	if err != nil {
		return fmt.Errorf("seal accepted proposal for block %d: %w", w.BlockID, err)
	}
	if _, err := q.Exec(ctx, `
		UPDATE blocks
		SET content = $1, caption = $2, choices = $3, content_key_id = $4, search_marks = $5,
		    status = $6, archived_at = $7, archived_by = $8,
		    version = $9, updated_by = $10, updated_session = $11, updated_at = $12
		WHERE id = $13
	`, sealedBlk.content, sealedBlk.caption, sealedBlk.choices, sealedBlk.keyID, sealedBlk.marks,
		w.Status, w.ArchivedAt, w.ArchivedBy, w.Version, w.ActorAgentID, w.SessionID, w.At, w.BlockID); err != nil {
		return fmt.Errorf("apply accepted proposal: %w", err)
	}
	return nil
}

func (r *ContentRepo) InsertAcceptedProposalVersion(ctx context.Context, w contentports.AcceptedBlockWrite, t contentports.ProposalAcceptTarget, proposalID int64) error {
	q := QuerierFromContext(ctx, r.pool)
	threadID, round, err := loadBlockThreadAndRound(ctx, q, w.BlockID)
	if err != nil {
		return err
	}
	sealedVer, err := r.crypto.sealBlockVersion(threadID, w.Content, w.Caption)
	if err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO block_versions (block_id, version, operation, content, attachment_id, caption, position, archived, status, proposal_id, by_agent, by_session, at, round, content_key_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
	`, w.BlockID, w.Version, t.Operation, sealedVer.content, t.BlockAttach, sealedVer.caption, t.BlockPos, t.Operation == "archive", w.Status, proposalID, w.ActorAgentID, w.SessionID, w.At, round, sealedVer.keyID); err != nil {
		return fmt.Errorf("insert accepted proposal version: %w", err)
	}
	return nil
}

func (r *ContentRepo) MarkProposalAccepted(ctx context.Context, proposalID int64, w contentports.AcceptedBlockWrite) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		UPDATE block_proposals
		SET state = 'accepted', decided_by = $1, decided_session = $2, decided_at = $3, result_version = $4
		WHERE id = $5
	`, w.ActorAgentID, w.SessionID, w.At, w.Version, proposalID); err != nil {
		return fmt.Errorf("mark proposal accepted: %w", err)
	}
	return nil
}

func (r *ContentRepo) LockBlockDeckForEdit(ctx context.Context, threadID, blockID int64) (contentports.LockedBlockDeck, error) {
	q := QuerierFromContext(ctx, r.pool)
	var out contentports.LockedBlockDeck
	err := q.QueryRow(ctx, `
		SELECT dt.deck_id, d.thread_id, dt.is_origin, dt.access_mode, d.owner_agent
		FROM blocks b
		JOIN decks d ON d.id = b.deck_id
		JOIN deck_threads dt ON dt.deck_id = d.id AND dt.thread_id = $2
		WHERE b.id = $1
		FOR SHARE OF dt
	`, blockID, threadID).Scan(&out.DeckID, &out.OriginID, &out.IsOrigin, &out.AccessMode, &out.OwnerAgent)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, domain.ErrNotFound
		}
		return out, fmt.Errorf("lock deck attachment for edit: %w", err)
	}
	return out, nil
}

func (r *ContentRepo) LoadBlockEditRow(ctx context.Context, blockID int64) (contentports.BlockEditRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		e             contentports.BlockEditRow
		blockThreadID int64
		blockKeyID    *string
		deckThreadID  int64
		deckKeyID     *string
	)
	err := q.QueryRow(ctx, `
		SELECT d.state, d.round, d.nature, d.thread_id, d.content_key_id,
		       b.type, b.version, b.position, b.archived_at, d.archived_at,
		       b.content, b.attachment_id, b.caption, b.status,
		       b.updated_at, COALESCE(ua.name, ''), COALESCE(um.name, ''),
		       d.choice, d.audience, b.choices, b.panel_id, b.recommended,
		       b.thread_id, b.content_key_id
		FROM blocks b
		JOIN decks d ON d.id = b.deck_id
		LEFT JOIN agents ua ON ua.id = b.updated_by
		LEFT JOIN machines um ON um.id = ua.machine_id
		WHERE b.id = $1
		FOR UPDATE OF d, b
	`, blockID).Scan(
		&e.DeckState, &e.DeckRound, &e.DeckNature, &deckThreadID, &deckKeyID,
		&e.BlockType, &e.Version, &e.Position, &e.Archived, &e.DeckArchived,
		&e.Content, &e.AttachmentID, &e.Caption, &e.Status,
		&e.UpdatedAt, &e.UpdatedBy, &e.UpdatedOn,
		&e.DeckChoiceRaw, &e.DeckAudience, &e.ChoicesRaw, &e.PanelID, &e.Recommended,
		&blockThreadID, &blockKeyID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return e, domain.ErrNotFound
		}
		return e, fmt.Errorf("load block for edit: %w", err)
	}
	if e.Content, err = r.crypto.openOptText("blocks", "content", blockThreadID, blockKeyID, e.Content); err != nil {
		return e, fmt.Errorf("decrypt block %d content for edit: %w", blockID, err)
	}
	if e.Caption, err = r.crypto.openOptText("blocks", "caption", blockThreadID, blockKeyID, e.Caption); err != nil {
		return e, fmt.Errorf("decrypt block %d caption for edit: %w", blockID, err)
	}
	if e.ChoicesRaw, err = r.crypto.openOptJSON("blocks", "choices", blockThreadID, blockKeyID, e.ChoicesRaw); err != nil {
		return e, fmt.Errorf("decrypt block %d choices for edit: %w", blockID, err)
	}
	if e.DeckChoiceRaw, err = r.crypto.openOptJSON("decks", "choice", deckThreadID, deckKeyID, e.DeckChoiceRaw); err != nil {
		return e, fmt.Errorf("decrypt deck choice for edit of block %d: %w", blockID, err)
	}
	return e, nil
}

func (r *ContentRepo) BlockAttachmentVisible(ctx context.Context, attachmentID, threadID int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var exists bool
	if err := q.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM attachments att
			WHERE att.id = $1
			  AND (
				att.thread_id = $2
				OR EXISTS (
					SELECT 1 FROM blocks b2
					JOIN deck_threads dt2 ON dt2.deck_id = b2.deck_id
					WHERE b2.attachment_id = att.id AND dt2.thread_id = $2
				)
			  )
		)
	`, attachmentID, threadID).Scan(&exists); err != nil {
		return false, fmt.Errorf("check attachment %d: %w", attachmentID, err)
	}
	return exists, nil
}

func (r *ContentRepo) UpdateBlockEdit(ctx context.Context, u contentports.BlockEditUpdate) error {
	q := QuerierFromContext(ctx, r.pool)
	threadID, err := loadBlockThreadID(ctx, q, u.BlockID)
	if err != nil {
		return err
	}
	sealedBlk, err := r.crypto.sealBlock(ctx, q, threadID, u.Content, u.Caption, u.ChoicesRaw)
	if err != nil {
		return fmt.Errorf("seal block %d edit: %w", u.BlockID, err)
	}
	if _, err := q.Exec(ctx, `
		UPDATE blocks
		SET content = $1, attachment_id = $2, caption = $3, version = $4, status = $5,
		    updated_by = $6, updated_session = $7, updated_at = $8, choices = $10, recommended = $11,
		    content_key_id = $12, search_marks = $13
		WHERE id = $9
	`, sealedBlk.content, u.AttachmentID, sealedBlk.caption, u.Version, u.Status, u.AgentID, u.SessionID, u.At, u.BlockID, sealedBlk.choices, u.Recommended, sealedBlk.keyID, sealedBlk.marks); err != nil {
		return fmt.Errorf("update block %d: %w", u.BlockID, err)
	}
	return nil
}

func (r *ContentRepo) InsertBlockEditVersion(ctx context.Context, u contentports.BlockEditUpdate, round, position int, archived bool) error {
	q := QuerierFromContext(ctx, r.pool)
	threadID, err := loadBlockThreadID(ctx, q, u.BlockID)
	if err != nil {
		return err
	}
	sealedVer, err := r.crypto.sealBlockVersion(threadID, u.Content, u.Caption)
	if err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO block_versions (
			block_id, version, round, operation, content, attachment_id, caption,
			position, archived, status, by_agent, by_session, at, content_key_id
		)
		VALUES ($1, $2, $3, 'edit', $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	`, u.BlockID, u.Version, round, sealedVer.content, u.AttachmentID, sealedVer.caption, position, archived, u.Status, u.AgentID, u.SessionID, u.At, sealedVer.keyID); err != nil {
		return fmt.Errorf("insert block edit version: %w", err)
	}
	return nil
}

func (r *ContentRepo) SetBlockBeside(ctx context.Context, blockID int64, beside bool) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `UPDATE blocks SET beside = $1 WHERE id = $2`, beside, blockID); err != nil {
		return fmt.Errorf("place block %d: %w", blockID, err)
	}
	return nil
}
