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

func (r *ContentRepo) ListBlockVersionSnapshots(ctx context.Context, blockIDs []int64) ([]contentports.BlockVersionSnapshot, error) {
	if len(blockIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT bv.block_id, b.thread_id, bv.version, bv.status, bv.content, bv.content_key_id
		FROM block_versions bv
		JOIN blocks b ON b.id = bv.block_id
		WHERE bv.block_id = ANY($1)
		ORDER BY bv.block_id, bv.version DESC
	`, blockIDs)
	if err != nil {
		return nil, fmt.Errorf("list block version snapshots: %w", err)
	}
	defer rows.Close()

	var out []contentports.BlockVersionSnapshot
	for rows.Next() {
		var (
			sn       contentports.BlockVersionSnapshot
			threadID int64
			keyID    *string
		)
		if err := rows.Scan(&sn.BlockID, &threadID, &sn.Version, &sn.Status, &sn.Content, &keyID); err != nil {
			return nil, fmt.Errorf("scan block version snapshot: %w", err)
		}
		if sn.Content, err = r.crypto.openOptText("block_versions", "content", threadID, keyID, sn.Content); err != nil {
			return nil, fmt.Errorf("decrypt block %d version %d content: %w", sn.BlockID, sn.Version, err)
		}
		out = append(out, sn)
	}
	return out, rows.Err()
}

func (r *ContentRepo) ListBlockVersions(ctx context.Context, blockID int64) ([]domain.BlockVersion, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT
			bv.version, bv.operation, bv.content, bv.attachment_id, bv.caption,
			bv.position, bv.archived, bv.status, bv.proposal_id, bv.at,
			b.thread_id, bv.content_key_id,
			a.id, a.name, m.name, a.agent_type, a.repo,
			bv.by_session, s.code, s.role
		FROM block_versions bv
		JOIN blocks b ON b.id = bv.block_id
		JOIN agents a ON a.id = bv.by_agent
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = bv.by_session
		WHERE bv.block_id = $1
		ORDER BY bv.version DESC
	`, blockID)
	if err != nil {
		return nil, fmt.Errorf("list block versions %d: %w", blockID, err)
	}
	defer rows.Close()

	items := make([]domain.BlockVersion, 0)
	for rows.Next() {
		var (
			v           domain.BlockVersion
			threadID    int64
			keyID       *string
			sessionCode *string
			sessionRole *string
		)
		if err := rows.Scan(
			&v.Version, &v.Operation, &v.Content, &v.AttachmentID, &v.Caption,
			&v.Position, &v.Archived, &v.Status, &v.ProposalID, &v.At,
			&threadID, &keyID,
			&v.Author.AgentID, &v.Author.Name, &v.Author.Machine, &v.Author.AgentType, &v.Author.Repo,
			&v.Author.SessionID, &sessionCode, &sessionRole,
		); err != nil {
			return nil, fmt.Errorf("scan block version: %w", err)
		}
		if v.Content, err = r.crypto.openOptText("block_versions", "content", threadID, keyID, v.Content); err != nil {
			return nil, fmt.Errorf("decrypt block %d version %d content: %w", blockID, v.Version, err)
		}
		if v.Caption, err = r.crypto.openOptText("block_versions", "caption", threadID, keyID, v.Caption); err != nil {
			return nil, fmt.Errorf("decrypt block %d version %d caption: %w", blockID, v.Version, err)
		}
		if sessionCode != nil {
			v.Author.SessionCode = *sessionCode
		}
		if sessionRole != nil {
			v.Author.SessionRole = *sessionRole
		}
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate block versions: %w", err)
	}
	return items, nil
}

func (r *ContentRepo) GetBlockView(ctx context.Context, threadID, blockID int64) (domain.Block, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		b           domain.Block
		keyID       *string
		ownerName   string
		updName     string
		attID       *int64
		attThreadID *int64
		attName     *string
		attType     *string
		attSize     *int64
		attKeyID    *string
		attDelAt    *time.Time
	)
	err := q.QueryRow(ctx, `
		SELECT b.id, b.deck_id, b.thread_id, b.position, b.round, b.type, b.content, b.attachment_id,
		       b.caption, b.status, b.version, b.created_by, b.created_session, b.created_at,
		       b.owner_agent, b.updated_by, b.updated_session, b.updated_at, b.archived_at, b.content_key_id,
		       COALESCE(ao.name, ''), COALESCE(au.name, ''),
		       att.id, att.thread_id, att.name, att.content_type, att.size_bytes, att.content_key_id, att.archived_at
		FROM blocks b
		JOIN deck_threads dt ON dt.deck_id = b.deck_id AND dt.thread_id = $2
		LEFT JOIN agents ao ON ao.id = b.owner_agent
		LEFT JOIN agents au ON au.id = b.updated_by
		LEFT JOIN attachments att ON att.id = b.attachment_id
		WHERE b.id = $1
	`, blockID, threadID).Scan(
		&b.ID, &b.DeckID, &b.ThreadID, &b.Position, &b.Round, &b.Type, &b.Content, &b.AttachmentID,
		&b.Caption, &b.Status, &b.Version, &b.CreatedBy, &b.CreatedSession, &b.CreatedAt,
		&b.OwnerAgent, &b.UpdatedBy, &b.UpdatedSession, &b.UpdatedAt, &b.ArchivedAt, &keyID,
		&ownerName, &updName,
		&attID, &attThreadID, &attName, &attType, &attSize, &attKeyID, &attDelAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Block{}, domain.ErrNotFound
		}
		return domain.Block{}, fmt.Errorf("load block %d: %w", blockID, err)
	}
	if b.Content, err = r.crypto.openOptText("blocks", "content", b.ThreadID, keyID, b.Content); err != nil {
		return domain.Block{}, fmt.Errorf("decrypt block %d content: %w", blockID, err)
	}
	if b.Caption, err = r.crypto.openOptText("blocks", "caption", b.ThreadID, keyID, b.Caption); err != nil {
		return domain.Block{}, fmt.Errorf("decrypt block %d caption: %w", blockID, err)
	}
	b.Owner = domain.ActorIdentity{AgentID: b.OwnerAgent, Name: ownerName}
	b.UpdatedByActor = domain.ActorIdentity{AgentID: b.UpdatedBy, Name: updName}
	if attID != nil {
		name := ""
		if attName != nil {
			name = *attName
		}
		ctype := ""
		if attType != nil {
			ctype = *attType
		}
		var size int64
		if attSize != nil {
			size = *attSize
		}
		var attTID int64
		if attThreadID != nil {
			attTID = *attThreadID
		}
		b.Attachment = &domain.BlockAttachment{
			ID:           *attID,
			ThreadID:     attTID,
			Name:         name,
			ContentType:  ctype,
			SizeBytes:    size,
			ContentKeyID: attKeyID,
			Deleted:      attDelAt != nil,
		}
	}
	return b, nil
}
