package postgres

// ContentRepo blocks: creation, detail reads, status updates, remarks and
// proposals.

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
	"time"
)

func (r *ContentRepo) CreateBlock(ctx context.Context, block domain.Block, now time.Time) (domain.Block, error) {
	q := QuerierFromContext(ctx, r.pool)
	pos := block.Position
	if pos <= 0 {
		err := q.QueryRow(ctx, `SELECT COALESCE(MAX(position), 0) + 1 FROM blocks WHERE deck_id = $1`, block.DeckID).Scan(&pos)
		if err != nil {
			return domain.Block{}, fmt.Errorf("compute next block position: %w", err)
		}
	} else {
		if _, err := q.Exec(ctx, `
			UPDATE blocks
			SET position = position + 1
			WHERE deck_id = $1 AND position >= $2
		`, block.DeckID, pos); err != nil {
			return domain.Block{}, fmt.Errorf("shift blocks for insertion at position %d: %w", pos, err)
		}
	}
	round := block.Round
	if round <= 0 {
		round = 1
	}
	choices, err := domain.EncodeBlockChoices(block.Choices)
	if err != nil {
		return domain.Block{}, fmt.Errorf("encode block choices: %w", err)
	}
	sealedContent, bk1, err := r.crypto.sealOptText("blocks", "content", block.ThreadID, block.Content)
	if err != nil {
		return domain.Block{}, fmt.Errorf("seal block content: %w", err)
	}
	sealedCaption, bk2, err := r.crypto.sealOptText("blocks", "caption", block.ThreadID, block.Caption)
	if err != nil {
		return domain.Block{}, fmt.Errorf("seal block caption: %w", err)
	}
	sealedChoices, bk3, err := r.crypto.sealOptJSON("blocks", "choices", block.ThreadID, choices)
	if err != nil {
		return domain.Block{}, fmt.Errorf("seal block choices: %w", err)
	}
	marks, err := r.crypto.blockSearchMarks(ctx, q, block.ThreadID, block.Content, block.Caption)
	if err != nil {
		return domain.Block{}, err
	}
	var id int64
	err = q.QueryRow(ctx, `
		INSERT INTO blocks (
			deck_id, thread_id, position, round, type, content, attachment_id, caption, status,
			version, created_by, created_session, created_at,
			owner_agent, updated_by, updated_session, updated_at, choices, beside, panel_id, recommended,
			content_key_id, search_marks, announced_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 1, $10, $11, $12, $13, $10, $11, $12, $14, $15, $16, $17, $18, $19, $20)
		RETURNING id
	`, block.DeckID, block.ThreadID, pos, round, block.Type, sealedContent, block.AttachmentID, sealedCaption, block.Status,
		block.CreatedBy, block.CreatedSession, now, block.OwnerAgent, sealedChoices, block.Beside, block.PanelID, block.Recommended,
		firstKeyID(bk1, bk2, bk3), marks, block.Claim.AnnouncedAt,
	).Scan(&id)
	if err != nil {
		return domain.Block{}, fmt.Errorf("insert block: %w", err)
	}

	verContent, vk1, err := r.crypto.sealOptText("block_versions", "content", block.ThreadID, block.Content)
	if err != nil {
		return domain.Block{}, fmt.Errorf("seal initial block version content: %w", err)
	}
	verCaption, vk2, err := r.crypto.sealOptText("block_versions", "caption", block.ThreadID, block.Caption)
	if err != nil {
		return domain.Block{}, fmt.Errorf("seal initial block version caption: %w", err)
	}
	_, err = q.Exec(ctx, `
		INSERT INTO block_versions (
			block_id, version, round, operation, content, attachment_id, caption,
			position, archived, status, by_agent, by_session, at, content_key_id
		) VALUES ($1, 1, $2, 'add', $3, $4, $5, $6, FALSE, $7, $8, $9, $10, $11)
	`, id, round, verContent, block.AttachmentID, verCaption, pos, block.Status, block.CreatedBy, block.CreatedSession, now, firstKeyID(vk1, vk2))
	if err != nil {
		return domain.Block{}, fmt.Errorf("insert initial block version: %w", err)
	}

	return r.GetBlock(ctx, block.ThreadID, id)
}

// GetBlockDetail returns a block hydrated like the deck listing: author, enclosing
// section, remarks and open proposals.
func (r *ContentRepo) GetBlockDetail(ctx context.Context, threadID, blockID int64) (domain.Block, error) {
	b, err := r.GetBlock(ctx, threadID, blockID)
	if err != nil {
		return domain.Block{}, err
	}
	if b.Type != "section" {
		q := QuerierFromContext(ctx, r.pool)
		var secID int64
		err := q.QueryRow(ctx, `
			SELECT id FROM blocks
			WHERE deck_id = $1 AND type = 'section' AND archived_at IS NULL AND position <= $2 AND id <> $3
			ORDER BY position DESC, id DESC
			LIMIT 1
		`, b.DeckID, b.Position, b.ID).Scan(&secID)
		if err == nil {
			b.SectionID = &secID
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return domain.Block{}, fmt.Errorf("lookup block section: %w", err)
		}
	}
	remarks, err := r.listBlockRemarks(ctx, b.ID)
	if err != nil {
		return domain.Block{}, err
	}
	b.Remarks = remarks
	proposals, err := r.ListBlockProposals(ctx, threadID, b.ID)
	if err != nil {
		return domain.Block{}, err
	}
	for _, p := range proposals {
		if p.State == "open" {
			b.OpenProposals = append(b.OpenProposals, p)
		}
	}
	return b, nil
}

func (r *ContentRepo) GetBlock(ctx context.Context, threadID, blockID int64) (domain.Block, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		b   domain.Block
		c   blockNullableColumns
		own blockChoiceColumns
	)
	err := scanBlockRow(q.QueryRow(ctx, `
		SELECT
			b.id, b.deck_id, b.thread_id, b.position, b.round, b.type,
			b.content, b.attachment_id, b.caption, b.status, b.version,
			b.created_by, b.created_session, b.owner_agent, b.updated_by, b.updated_session,
			b.created_at, b.updated_at, b.archived_at, b.archived_by,
			a.name, m.name, a.agent_type, a.repo,
			s.code, s.role,
			oa.name, om.name, oa.agent_type, oa.repo,
			ua.name, um.name, ua.agent_type, ua.repo,
			us.code, us.role,
			att.id, att.thread_id, att.name, att.content_type, att.size_bytes, att.content_key_id,
			b.writer_session, b.writing_since, b.announced_at, ws.ended_at,
			wa.name, wm.name, wa.agent_type, wa.repo, ws.code, ws.role, ws.agent_id,
			b.panel_id, EXISTS (SELECT 1 FROM blocks c WHERE c.panel_id = b.id AND c.archived_at IS NULL),
			b.beside, b.recommended, b.choices, b.content_key_id, dk.nature, dk.choice, dk.thread_id, dk.content_key_id
		FROM blocks b
		JOIN decks dk ON dk.id = b.deck_id
		JOIN deck_threads dt ON dt.deck_id = b.deck_id AND dt.thread_id = $1
		JOIN agents a ON a.id = b.created_by
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = b.created_session
		LEFT JOIN agents oa ON oa.id = b.owner_agent
		LEFT JOIN machines om ON om.id = oa.machine_id
		LEFT JOIN agents ua ON ua.id = b.updated_by
		LEFT JOIN machines um ON um.id = ua.machine_id
		LEFT JOIN sessions us ON us.id = b.updated_session
		LEFT JOIN attachments att ON att.id = b.attachment_id
		LEFT JOIN sessions ws ON ws.id = b.writer_session
		LEFT JOIN agents wa ON wa.id = ws.agent_id
		LEFT JOIN machines wm ON wm.id = wa.machine_id
		WHERE b.id = $2
	`, threadID, blockID), &b, &c, &own)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Block{}, domain.ErrNotFound
		}
		return domain.Block{}, fmt.Errorf("get block (%d, %d): %w", threadID, blockID, err)
	}
	if err := r.decryptScannedBlock(&b, &own); err != nil {
		return domain.Block{}, fmt.Errorf("decrypt block (%d, %d): %w", threadID, blockID, err)
	}
	b.Choices = own.resolve(b)
	hydrateBlockActors(&b, c)
	return b, nil
}

func (r *ContentRepo) UpdateBlockStatus(
	ctx context.Context,
	threadID, blockID int64,
	status *string,
	expectedVersion int,
	byAgent int64,
	bySession *int64,
	now time.Time,
) (domain.Block, error) {
	q := QuerierFromContext(ctx, r.pool)
	cur, err := r.GetBlock(ctx, threadID, blockID)
	if err != nil {
		return domain.Block{}, err
	}
	if cur.ArchivedAt != nil {
		return domain.Block{}, domain.Conflict(
			apiv3.CodeBlockArchived,
			"Cannot set verdict on an archived block.",
			"Restore the block first.",
		)
	}
	if cur.Type == "section" {
		return domain.Block{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Section blocks do not have a verdict status.",
			"Set verdicts on text or attachment blocks instead.",
			apiv3.FieldProblem{Name: "block_id", Problem: "section blocks do not have a status"},
		)
	}
	if expectedVersion > 0 && cur.Version != expectedVersion {
		return domain.Block{}, domain.Conflict(
			apiv3.CodeStaleVersion,
			fmt.Sprintf("Block version mismatch: expected %d, current is %d.", expectedVersion, cur.Version),
			"Reload the deck and retry with the current block version.",
		)
	}

	var newVersion int
	err = q.QueryRow(ctx, `
		UPDATE blocks
		SET status = $1, version = version + 1, updated_by = $2, updated_session = $3, updated_at = $4
		WHERE id = $5 AND deck_id = $6 AND version = $7
		RETURNING version
	`, status, byAgent, bySession, now, blockID, cur.DeckID, cur.Version).Scan(&newVersion)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Block{}, domain.Conflict(
				apiv3.CodeStaleVersion,
				"Block was modified concurrently.",
				"Reload the deck and retry.",
			)
		}
		return domain.Block{}, fmt.Errorf("update block status %d: %w", blockID, err)
	}

	var deckRound int
	if err := q.QueryRow(ctx, `SELECT round FROM decks WHERE id = $1`, cur.DeckID).Scan(&deckRound); err != nil || deckRound <= 0 {
		deckRound = cur.Round
	}
	if deckRound <= 0 {
		deckRound = 1
	}
	verContent, vk1, err := r.crypto.sealOptText("block_versions", "content", cur.ThreadID, cur.Content)
	if err != nil {
		return domain.Block{}, fmt.Errorf("seal block status version content: %w", err)
	}
	verCaption, vk2, err := r.crypto.sealOptText("block_versions", "caption", cur.ThreadID, cur.Caption)
	if err != nil {
		return domain.Block{}, fmt.Errorf("seal block status version caption: %w", err)
	}
	_, err = q.Exec(ctx, `
		INSERT INTO block_versions (
			block_id, version, round, operation, content, attachment_id, caption,
			position, archived, status, by_agent, by_session, at, content_key_id
		) VALUES ($1, $2, $3, 'status', $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	`, blockID, newVersion, deckRound, verContent, cur.AttachmentID, verCaption, cur.Position, cur.ArchivedAt != nil, status, byAgent, bySession, now, firstKeyID(vk1, vk2))
	if err != nil {
		return domain.Block{}, fmt.Errorf("insert block status version: %w", err)
	}

	return r.GetBlock(ctx, threadID, blockID)
}

func (r *ContentRepo) CreateBlockRemark(ctx context.Context, remark domain.BlockRemark, now time.Time) (domain.BlockRemark, error) {
	q := QuerierFromContext(ctx, r.pool)
	round := remark.Round
	if round <= 0 {
		round = 1
	}
	sealedBody, rk1, err := r.crypto.sealText("block_remarks", "body", remark.ThreadID, remark.Body)
	if err != nil {
		return domain.BlockRemark{}, fmt.Errorf("seal block remark body: %w", err)
	}
	sealedAnchor, rk2, err := r.crypto.sealOptJSON("block_remarks", "anchor", remark.ThreadID, remark.Anchor)
	if err != nil {
		return domain.BlockRemark{}, fmt.Errorf("seal block remark anchor: %w", err)
	}
	var id int64
	err = q.QueryRow(ctx, `
		INSERT INTO block_remarks (
			block_id, deck_id, thread_id, round, reply_to, body, by_agent, by_session, at, anchor, anchor_version, content_key_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id
	`, remark.BlockID, remark.DeckID, remark.ThreadID, round, remark.ReplyTo, sealedBody,
		remark.ByAgent, remark.BySession, now, sealedAnchor, remark.AnchorVersion, firstKeyID(rk1, rk2),
	).Scan(&id)
	if err != nil {
		return domain.BlockRemark{}, fmt.Errorf("insert block remark: %w", err)
	}
	remark.ID = id
	remark.Round = round
	remark.At = now
	return remark, nil
}

func (r *ContentRepo) CreateBlockProposal(ctx context.Context, prop domain.BlockProposal, now time.Time) (domain.BlockProposal, error) {
	q := QuerierFromContext(ctx, r.pool)
	sealedContent, pk1, err := r.crypto.sealOptText("block_proposals", "content", prop.ThreadID, prop.Content)
	if err != nil {
		return domain.BlockProposal{}, fmt.Errorf("seal block proposal content: %w", err)
	}
	sealedCaption, pk2, err := r.crypto.sealOptText("block_proposals", "caption", prop.ThreadID, prop.Caption)
	if err != nil {
		return domain.BlockProposal{}, fmt.Errorf("seal block proposal caption: %w", err)
	}
	sealedReason, pk3, err := r.crypto.sealOptText("block_proposals", "reason", prop.ThreadID, prop.Reason)
	if err != nil {
		return domain.BlockProposal{}, fmt.Errorf("seal block proposal reason: %w", err)
	}
	var id int64
	err = q.QueryRow(ctx, `
		INSERT INTO block_proposals (
			block_id, deck_id, thread_id, operation, content, caption, reason,
			version_base, state, by_agent, by_session, at, content_key_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'open', $9, $10, $11, $12)
		RETURNING id
	`, prop.BlockID, prop.DeckID, prop.ThreadID, prop.Operation, sealedContent, sealedCaption, sealedReason,
		prop.VersionBase, prop.ByAgent, prop.BySession, now, firstKeyID(pk1, pk2, pk3),
	).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.BlockProposal{}, domain.Conflict(
				apiv3.CodeAlreadyOpen,
				"You already have an open proposal on this block.",
				"Withdraw or wait for the existing proposal to be decided before opening another.",
			)
		}
		return domain.BlockProposal{}, fmt.Errorf("insert block proposal: %w", err)
	}
	prop.ID = id
	prop.State = "open"
	prop.At = now
	return prop, nil
}

func (r *ContentRepo) ListBlockProposals(ctx context.Context, threadID, blockID int64) ([]domain.BlockProposal, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT
			bp.id, bp.block_id, bp.deck_id, bp.thread_id, bp.operation,
			bp.content, bp.caption, bp.reason, bp.version_base, bp.state,
			bp.by_agent, bp.by_session, bp.at,
			bp.decided_by, bp.decided_session, bp.decided_at, bp.decision_reason, bp.result_version,
			bp.content_key_id,
			a.name, m.name, a.agent_type, a.repo,
			s.code, s.role
		FROM block_proposals bp
		JOIN deck_threads dt ON dt.deck_id = bp.deck_id AND dt.thread_id = $1
		JOIN agents a ON a.id = bp.by_agent
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = bp.by_session
		WHERE bp.block_id = $2
		ORDER BY bp.id ASC
	`, threadID, blockID)
	if err != nil {
		return nil, fmt.Errorf("list block proposals for block %d: %w", blockID, err)
	}
	defer rows.Close()

	var out []domain.BlockProposal
	for rows.Next() {
		var (
			p           domain.BlockProposal
			keyID       *string
			sessionCode *string
			sessionRole *string
		)
		if err := rows.Scan(
			&p.ID, &p.BlockID, &p.DeckID, &p.ThreadID, &p.Operation,
			&p.Content, &p.Caption, &p.Reason, &p.VersionBase, &p.State,
			&p.ByAgent, &p.BySession, &p.At,
			&p.DecidedBy, &p.DecidedSession, &p.DecidedAt, &p.DecisionReason, &p.ResultVersion,
			&keyID,
			&p.Author.Name, &p.Author.Machine, &p.Author.AgentType, &p.Author.Repo,
			&sessionCode, &sessionRole,
		); err != nil {
			return nil, fmt.Errorf("scan block proposal: %w", err)
		}
		if err := r.decryptProposal(&p, keyID); err != nil {
			return nil, fmt.Errorf("decrypt block proposal %d: %w", p.ID, err)
		}
		p.Author.AgentID = p.ByAgent
		p.Author.SessionID = p.BySession
		if sessionCode != nil {
			p.Author.SessionCode = *sessionCode
		}
		if sessionRole != nil {
			p.Author.SessionRole = *sessionRole
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *ContentRepo) decryptProposal(p *domain.BlockProposal, keyID *string) error {
	var err error
	if p.Content, err = r.crypto.openOptText("block_proposals", "content", p.ThreadID, keyID, p.Content); err != nil {
		return err
	}
	if p.Caption, err = r.crypto.openOptText("block_proposals", "caption", p.ThreadID, keyID, p.Caption); err != nil {
		return err
	}
	if p.Reason, err = r.crypto.openOptText("block_proposals", "reason", p.ThreadID, keyID, p.Reason); err != nil {
		return err
	}
	if p.DecisionReason, err = r.crypto.openOptText("block_proposals", "decision_reason", p.ThreadID, keyID, p.DecisionReason); err != nil {
		return err
	}
	return nil
}

// --- Gateways ---
