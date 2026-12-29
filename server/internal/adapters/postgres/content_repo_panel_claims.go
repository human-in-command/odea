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

func (r *ContentRepo) LockPanelClaim(ctx context.Context, blockID int64) (contentports.PanelState, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var panelID int64
	err := querier.QueryRow(ctx, `
		SELECT p.id
		FROM blocks b
		JOIN blocks p ON p.id = COALESCE(b.panel_id, b.id)
		WHERE b.id = $1
		FOR UPDATE OF p
	`, blockID).Scan(&panelID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return contentports.PanelState{}, domain.ErrNotFound
		}
		return contentports.PanelState{}, fmt.Errorf("lock the panel of block %d: %w", blockID, err)
	}
	var (
		out   contentports.PanelState
		claim panelClaimColumns
	)
	err = querier.QueryRow(ctx, `
		SELECT p.id, p.type, p.position, p.archived_at, d.archived_at,
		       p.writer_session, p.writing_since, p.announced_at, ws.ended_at,
		       wa.name, wm.name, wa.agent_type, wa.repo, ws.code, ws.role, ws.agent_id
		FROM blocks p
		JOIN decks d ON d.id = p.deck_id
		LEFT JOIN sessions ws ON ws.id = p.writer_session
		LEFT JOIN agents wa ON wa.id = ws.agent_id
		LEFT JOIN machines wm ON wm.id = wa.machine_id
		WHERE p.id = $1
	`, panelID).Scan(
		&out.Block.ID, &out.Block.Type, &out.Block.Position,
		&out.Block.ArchivedAt, &out.DeckArchived,
		&claim.sessionID, &claim.since, &claim.announcedAt, &claim.endedAt,
		&claim.name, &claim.machine, &claim.agentType, &claim.repo, &claim.code, &claim.role, &claim.agentID,
	)
	if err != nil {
		return contentports.PanelState{}, fmt.Errorf("read panel %d: %w", panelID, err)
	}
	out.Block.Claim = claim.claim()
	return out, nil
}

func (r *ContentRepo) SetPanelWriter(ctx context.Context, panelID int64, sessionID *int64, since *time.Time) error {
	querier := QuerierFromContext(ctx, r.pool)
	if _, err := querier.Exec(ctx, `UPDATE blocks SET writer_session = $1, writing_since = $2 WHERE id = $3`, sessionID, since, panelID); err != nil {
		return fmt.Errorf("set the writer of panel %d: %w", panelID, err)
	}
	return nil
}

func (r *ContentRepo) MarkPanelWritten(ctx context.Context, panelID int64) error {
	querier := QuerierFromContext(ctx, r.pool)
	if _, err := querier.Exec(ctx, `UPDATE blocks SET announced_at = NULL WHERE id = $1 AND announced_at IS NOT NULL`, panelID); err != nil {
		return fmt.Errorf("mark panel %d written: %w", panelID, err)
	}
	return nil
}
