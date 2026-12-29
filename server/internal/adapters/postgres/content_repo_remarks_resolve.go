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

func (r *ContentRepo) GetRemarkForResolution(ctx context.Context, threadID, remarkID int64) (contentports.RemarkResolutionTarget, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		out        contentports.RemarkResolutionTarget
		keyID      *string
		authorName string
		authorType string
	)
	err := q.QueryRow(ctx, `
		SELECT r.id, r.block_id, r.deck_id, r.thread_id, r.body, r.by_agent, r.by_session, r.at,
		       r.anchor, r.anchor_version, r.content_key_id, r.resolved_at, COALESCE(r.resolved_by, ''),
		       COALESCE(a.name, ''), COALESCE(a.agent_type, ''),
		       d.archived_at, d.owner_agent, b.owner_agent,
		       d.thread_id, dt.is_origin, dt.access_mode
		FROM block_remarks r
		JOIN decks d ON d.id = r.deck_id
		JOIN deck_threads dt ON dt.deck_id = r.deck_id AND dt.thread_id = $2
		LEFT JOIN blocks b ON b.id = r.block_id
		LEFT JOIN agents a ON a.id = r.by_agent
		WHERE r.id = $1
	`, remarkID, threadID).Scan(
		&out.Remark.ID, &out.Remark.BlockID, &out.Remark.DeckID, &out.Remark.ThreadID,
		&out.Remark.Body, &out.Remark.ByAgent, &out.Remark.BySession, &out.Remark.At,
		&out.Remark.Anchor, &out.Remark.AnchorVersion, &keyID, &out.Remark.ResolvedAt, &out.Remark.ResolvedBy,
		&authorName, &authorType,
		&out.DeckArchived, &out.DeckOwner, &out.BlockOwner,
		&out.Deck.OriginID, &out.Deck.IsOrigin, &out.Deck.AccessMode,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, domain.ErrNotFound
		}
		return out, fmt.Errorf("load remark %d: %w", remarkID, err)
	}
	if out.Remark.Body, err = r.crypto.openText("block_remarks", "body", out.Remark.ThreadID, keyID, out.Remark.Body); err != nil {
		return out, fmt.Errorf("decrypt remark %d body: %w", remarkID, err)
	}
	if out.Remark.Anchor, err = r.crypto.openOptJSON("block_remarks", "anchor", out.Remark.ThreadID, keyID, out.Remark.Anchor); err != nil {
		return out, fmt.Errorf("decrypt remark %d anchor: %w", remarkID, err)
	}
	out.Deck.DeckID = out.Remark.DeckID
	out.Deck.OwnerAgent = out.DeckOwner
	out.Remark.Author = domain.ActorIdentity{AgentID: out.Remark.ByAgent, Name: authorName, AgentType: authorType}
	return out, nil
}

func (r *ContentRepo) ResolveBlockRemark(ctx context.Context, remarkID int64, resolvedBy string, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		UPDATE block_remarks SET resolved_at = $1, resolved_by = $2 WHERE id = $3
	`, now, resolvedBy, remarkID); err != nil {
		return fmt.Errorf("resolve remark %d: %w", remarkID, err)
	}
	return nil
}

func (r *ContentRepo) ReopenBlockRemark(ctx context.Context, remarkID int64) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		UPDATE block_remarks SET resolved_at = NULL, resolved_by = NULL WHERE id = $1
	`, remarkID); err != nil {
		return fmt.Errorf("reopen remark %d: %w", remarkID, err)
	}
	return nil
}
