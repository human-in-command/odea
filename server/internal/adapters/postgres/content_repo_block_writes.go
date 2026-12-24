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
	var p contentports.BlockPanel
	err := q.QueryRow(ctx, `
		SELECT p.id, p.status, p.choices
		FROM blocks c
		JOIN blocks p ON p.id = c.panel_id
		WHERE c.id = $1
		FOR UPDATE OF p
	`, contentID).Scan(&p.ID, &p.Status, &p.ChoicesRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, domain.ErrNotFound
	}
	if err != nil {
		return p, fmt.Errorf("load the panel of block %d: %w", contentID, err)
	}
	return p, nil
}

func (r *ContentRepo) ReopenBlockPanel(ctx context.Context, panelID int64, status *string, agentID int64, sessionID *int64, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		WITH panel AS (
			UPDATE blocks
			SET status = $2, version = version + 1, updated_by = $3, updated_session = $4, updated_at = $5
			WHERE id = $1
			RETURNING *
		)
		INSERT INTO block_versions (block_id, version, round, operation, content, attachment_id, caption, position, archived, status, by_agent, by_session, at)
		SELECT panel.id, panel.version, d.round, 'status', panel.content, panel.attachment_id, panel.caption, panel.position, FALSE, panel.status, $3, $4, $5
		FROM panel JOIN decks d ON d.id = panel.deck_id
	`, panelID, status, agentID, sessionID, now); err != nil {
		return fmt.Errorf("ask the decision of panel %d again: %w", panelID, err)
	}
	return nil
}

func (r *ContentRepo) ArchivePanelContents(ctx context.Context, panelID, agentID int64, sessionID *int64, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		WITH content AS (
			UPDATE blocks
			SET archived_at = $4, archived_by = $2, version = version + 1, updated_by = $2, updated_session = $3, updated_at = $4
			WHERE panel_id = $1 AND archived_at IS NULL
			RETURNING *
		)
		INSERT INTO block_versions (block_id, version, round, operation, content, attachment_id, caption, position, archived, status, by_agent, by_session, at)
		SELECT c.id, c.version, d.round, 'archive', c.content, c.attachment_id, c.caption, c.position, TRUE, c.status, $2, $3, $4
		FROM content c JOIN decks d ON d.id = c.deck_id
	`, panelID, agentID, sessionID, now); err != nil {
		return fmt.Errorf("archive the contents of panel %d: %w", panelID, err)
	}
	return nil
}

func (r *ContentRepo) RestorePanelContents(ctx context.Context, panelID, agentID int64, sessionID *int64, archivedAt, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		WITH content AS (
			UPDATE blocks
			SET archived_at = NULL, archived_by = NULL, version = version + 1, updated_by = $2, updated_session = $3, updated_at = $4
			WHERE panel_id = $1 AND archived_at = $5
			RETURNING *
		)
		INSERT INTO block_versions (block_id, version, round, operation, content, attachment_id, caption, position, archived, status, by_agent, by_session, at)
		SELECT c.id, c.version, d.round, 'restore', c.content, c.attachment_id, c.caption, c.position, FALSE, c.status, $2, $3, $4
		FROM content c JOIN decks d ON d.id = c.deck_id
	`, panelID, agentID, sessionID, now, archivedAt); err != nil {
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
	var st contentports.BlockArchiveState
	err := q.QueryRow(ctx, `
		SELECT b.version, b.position, b.archived_at, d.archived_at,
		       EXISTS (SELECT 1 FROM blocks p WHERE p.id = b.panel_id AND p.archived_at IS NOT NULL),
		       d.round,
		       b.content, b.attachment_id, b.caption, b.status
		FROM blocks b
		JOIN decks d ON d.id = b.deck_id
		WHERE b.id = $1
		FOR UPDATE OF b
	`, blockID).Scan(&st.Version, &st.Position, &st.Archived, &st.DeckArchived, &st.PanelArchived, &st.DeckRound, &st.Content, &st.AttachmentID, &st.Caption, &st.Status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return st, domain.ErrNotFound
		}
		return st, fmt.Errorf("load block for archive: %w", err)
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
	if _, err := q.Exec(ctx, `
		INSERT INTO block_versions (block_id, version, round, operation, content, attachment_id, caption, position, archived, status, by_agent, by_session, at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	`, blockID, version, round, operation, st.Content, st.AttachmentID, st.Caption, st.Position, archive, st.Status, agentID, sessionID, now); err != nil {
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
	var st contentports.BlockCorrectionState
	err := q.QueryRow(ctx, `
		SELECT b.type, b.version, b.position, b.archived_at, d.archived_at,
		       b.content, b.attachment_id, b.caption, b.status
		FROM blocks b
		JOIN decks d ON d.id = b.deck_id
		WHERE b.id = $1
		FOR UPDATE OF b
	`, blockID).Scan(&st.Type, &st.Version, &st.Position, &st.Archived, &st.DeckArchived, &st.Content, &st.AttachmentID, &st.Caption, &st.Status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return st, domain.ErrNotFound
		}
		return st, fmt.Errorf("load block for correction: %w", err)
	}
	return st, nil
}

func (r *ContentRepo) InsertAcceptedCorrectionProposal(ctx context.Context, p contentports.BlockCorrectionProposal) (int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var propID int64
	err := q.QueryRow(ctx, `
		INSERT INTO block_proposals (
			block_id, deck_id, thread_id, operation, content, caption, reason,
			version_base, state, by_agent, at, decided_by, decided_at, result_version
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'accepted', $9, $10, $9, $10, $11)
		RETURNING id
	`, p.BlockID, p.DeckID, p.ThreadID, p.Operation, p.Content, p.Caption, p.Reason, p.VersionBase, p.HumanAgentID, p.At, p.VersionBase+1).Scan(&propID)
	if err != nil {
		return 0, fmt.Errorf("insert accepted correction proposal: %w", err)
	}
	return propID, nil
}

func (r *ContentRepo) ApplyBlockCorrection(ctx context.Context, w contentports.BlockCorrectionWrite) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		UPDATE blocks
		SET content = $1, caption = $2, status = $3, archived_at = $4, archived_by = $5,
		    version = $6, updated_by = $7, updated_session = NULL, updated_at = $8
		WHERE id = $9
	`, w.Content, w.Caption, w.Status, w.ArchivedAt, w.ArchivedBy, w.Version, w.HumanAgentID, w.At, w.BlockID); err != nil {
		return fmt.Errorf("apply correction to block: %w", err)
	}
	return nil
}

func (r *ContentRepo) InsertCorrectionBlockVersion(ctx context.Context, v contentports.BlockCorrectionVersion) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		INSERT INTO block_versions (block_id, version, operation, content, attachment_id, caption, position, archived, status, proposal_id, by_agent, at, round)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12,
			(SELECT d.round FROM blocks b JOIN decks d ON d.id = b.deck_id WHERE b.id = $1))
	`, v.BlockID, v.Version, v.Operation, v.Content, v.AttachmentID, v.Caption, v.Position, v.Archived, v.Status, v.ProposalID, v.HumanAgentID, v.At); err != nil {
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
	var t contentports.ProposalAcceptTarget
	err := q.QueryRow(ctx, `
		SELECT p.block_id, p.thread_id, p.operation, p.content, p.caption, p.version_base, p.state,
		       b.owner_agent, b.type, b.version, b.position, b.content, b.attachment_id,
		       b.caption, b.status, b.archived_at, d.archived_at
		FROM block_proposals p
		JOIN blocks b ON b.id = p.block_id
		JOIN decks d ON d.id = p.deck_id
		WHERE p.id = $1
		FOR UPDATE OF p, b
	`, proposalID).Scan(
		&t.BlockID, &t.ThreadID, &t.Operation, &t.Content, &t.Caption, &t.VersionBase, &t.State,
		&t.BlockOwner, &t.BlockType, &t.BlockVersion, &t.BlockPos, &t.BlockContent, &t.BlockAttach,
		&t.BlockCaption, &t.BlockStatus, &t.BlockArchive, &t.DeckArchived,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return t, domain.ErrNotFound
		}
		return t, fmt.Errorf("load proposal for accept: %w", err)
	}
	return t, nil
}

func (r *ContentRepo) ApplyAcceptedProposalToBlock(ctx context.Context, w contentports.AcceptedBlockWrite) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		UPDATE blocks
		SET content = $1, caption = $2, status = $3, archived_at = $4, archived_by = $5,
		    version = $6, updated_by = $7, updated_session = $8, updated_at = $9
		WHERE id = $10
	`, w.Content, w.Caption, w.Status, w.ArchivedAt, w.ArchivedBy, w.Version, w.ActorAgentID, w.SessionID, w.At, w.BlockID); err != nil {
		return fmt.Errorf("apply accepted proposal: %w", err)
	}
	return nil
}

func (r *ContentRepo) InsertAcceptedProposalVersion(ctx context.Context, w contentports.AcceptedBlockWrite, t contentports.ProposalAcceptTarget, proposalID int64) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		INSERT INTO block_versions (block_id, version, operation, content, attachment_id, caption, position, archived, status, proposal_id, by_agent, by_session, at, round)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13,
			(SELECT d.round FROM blocks b JOIN decks d ON d.id = b.deck_id WHERE b.id = $1))
	`, w.BlockID, w.Version, t.Operation, w.Content, t.BlockAttach, w.Caption, t.BlockPos, t.Operation == "archive", w.Status, proposalID, w.ActorAgentID, w.SessionID, w.At); err != nil {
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
	var e contentports.BlockEditRow
	err := q.QueryRow(ctx, `
		SELECT d.state, d.round, d.nature,
		       b.type, b.version, b.position, b.archived_at, d.archived_at,
		       b.content, b.attachment_id, b.caption, b.status,
		       b.updated_at, COALESCE(ua.name, ''), COALESCE(um.name, ''),
		       d.choice, d.audience, b.choices, b.panel_id, b.recommended
		FROM blocks b
		JOIN decks d ON d.id = b.deck_id
		LEFT JOIN agents ua ON ua.id = b.updated_by
		LEFT JOIN machines um ON um.id = ua.machine_id
		WHERE b.id = $1
		FOR UPDATE OF d, b
	`, blockID).Scan(
		&e.DeckState, &e.DeckRound, &e.DeckNature,
		&e.BlockType, &e.Version, &e.Position, &e.Archived, &e.DeckArchived,
		&e.Content, &e.AttachmentID, &e.Caption, &e.Status,
		&e.UpdatedAt, &e.UpdatedBy, &e.UpdatedOn,
		&e.DeckChoiceRaw, &e.DeckAudience, &e.ChoicesRaw, &e.PanelID, &e.Recommended,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return e, domain.ErrNotFound
		}
		return e, fmt.Errorf("load block for edit: %w", err)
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

func (r *ContentRepo) AdvanceDeckRoundOnBlockEdit(ctx context.Context, deckID int64, round int) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		UPDATE decks SET round = $1, state = 'draft' WHERE id = $2
	`, round, deckID); err != nil {
		return fmt.Errorf("advance deck round on block edit: %w", err)
	}
	return nil
}

func (r *ContentRepo) UpdateBlockEdit(ctx context.Context, u contentports.BlockEditUpdate) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		UPDATE blocks
		SET content = $1, attachment_id = $2, caption = $3, version = $4, status = $5,
		    updated_by = $6, updated_session = $7, updated_at = $8, choices = $10, recommended = $11
		WHERE id = $9
	`, u.Content, u.AttachmentID, u.Caption, u.Version, u.Status, u.AgentID, u.SessionID, u.At, u.BlockID, u.ChoicesRaw, u.Recommended); err != nil {
		return fmt.Errorf("update block %d: %w", u.BlockID, err)
	}
	return nil
}

func (r *ContentRepo) InsertBlockEditVersion(ctx context.Context, u contentports.BlockEditUpdate, round, position int, archived bool) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		INSERT INTO block_versions (
			block_id, version, round, operation, content, attachment_id, caption,
			position, archived, status, by_agent, by_session, at
		)
		VALUES ($1, $2, $3, 'edit', $4, $5, $6, $7, $8, $9, $10, $11, $12)
	`, u.BlockID, u.Version, round, u.Content, u.AttachmentID, u.Caption, position, archived, u.Status, u.AgentID, u.SessionID, u.At); err != nil {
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
