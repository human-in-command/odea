package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

func (r *ContentRepo) ListDeckPreparationBlocks(ctx context.Context, deckIDs []int64) (map[int64][]domain.Block, error) {
	out := make(map[int64][]domain.Block, len(deckIDs))
	if len(deckIDs) == 0 {
		return out, nil
	}
	querier := QuerierFromContext(ctx, r.pool)
	rows, err := querier.Query(ctx, `
		SELECT b.id, b.deck_id, b.thread_id, b.type, b.content, b.caption, b.panel_id, b.beside,
		       b.choices, b.content_key_id, dk.nature, dk.choice, dk.thread_id, dk.content_key_id,
		       b.created_by, COALESCE(ca.agent_type, ''),
		       b.updated_by, COALESCE(ua.agent_type, ''),
		       b.writer_session, b.writing_since, b.announced_at, ws.ended_at,
		       COALESCE(ws.agent_id, 0), COALESCE(wa.agent_type, '')
		FROM blocks b
		JOIN decks dk ON dk.id = b.deck_id
		LEFT JOIN agents ca ON ca.id = b.created_by
		LEFT JOIN agents ua ON ua.id = b.updated_by
		LEFT JOIN sessions ws ON ws.id = b.writer_session
		LEFT JOIN agents wa ON wa.id = ws.agent_id
		WHERE b.deck_id = ANY($1::bigint[]) AND b.archived_at IS NULL
		ORDER BY b.deck_id, b.position ASC, b.id ASC
	`, deckIDs)
	if err != nil {
		return nil, fmt.Errorf("list deck preparation blocks: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			blk     domain.Block
			own     blockChoiceColumns
			endedAt *time.Time
		)
		if err := rows.Scan(
			&blk.ID, &blk.DeckID, &blk.ThreadID, &blk.Type, &blk.Content, &blk.Caption, &blk.PanelID, &blk.Beside,
			&own.choices, &own.blockKeyID, &own.deckNature, &own.deckChoices, &own.deckThreadID, &own.deckKeyID,
			&blk.CreatedBy, &blk.Author.AgentType,
			&blk.UpdatedBy, &blk.UpdatedByActor.AgentType,
			&blk.Claim.SessionID, &blk.Claim.Since, &blk.Claim.AnnouncedAt, &endedAt,
			&blk.Claim.Writer.AgentID, &blk.Claim.Writer.AgentType,
		); err != nil {
			return nil, fmt.Errorf("scan deck preparation block: %w", err)
		}
		if err := r.decryptScannedBlock(&blk, &own); err != nil {
			return nil, fmt.Errorf("decrypt deck preparation block %d: %w", blk.ID, err)
		}
		blk.Choices = own.resolve(blk)
		blk.Claim.SessionEnded = endedAt != nil
		out[blk.DeckID] = append(out[blk.DeckID], blk)
	}
	return out, rows.Err()
}

// ListDeckTurnFacts reads the live blocks (choices resolved as the deck shows them) and the
// open remarks of many decks. A deck with neither still gets an entry.
func (r *ContentRepo) ListDeckTurnFacts(ctx context.Context, deckIDs []int64) (map[int64]domain.Deck, error) {
	out := make(map[int64]domain.Deck, len(deckIDs))
	if len(deckIDs) == 0 {
		return out, nil
	}
	blockRows, err := r.deckRows(ctx, deckFactTurnBlocks, 1, deckIDs, deckTurnBlocksSQL("$1"), deckIDs)
	if err != nil {
		return nil, fmt.Errorf("list deck turn blocks: %w", err)
	}
	blockIndex, err := r.scanDeckTurnBlocks(blockRows, out)
	blockRows.Close()
	if err != nil {
		return nil, err
	}

	remarkRows, err := r.deckRows(ctx, deckFactTurnRemarks, 2, deckIDs, deckTurnRemarksSQL("$1"), deckIDs)
	if err != nil {
		return nil, fmt.Errorf("list deck turn remarks: %w", err)
	}
	defer remarkRows.Close()
	for remarkRows.Next() {
		var rm domain.BlockRemark
		if err := remarkRows.Scan(&rm.ID, &rm.BlockID, &rm.DeckID, &rm.Author.AgentType, &rm.Round, &rm.At); err != nil {
			return nil, fmt.Errorf("scan deck turn remark: %w", err)
		}
		attachTurnRemark(out, blockIndex, rm)
	}
	return out, remarkRows.Err()
}

// scanDeckTurnBlocks appends each live block to its deck in out and returns the position of
// every block by its ID, so its remarks can be attached.
func (r *ContentRepo) scanDeckTurnBlocks(rows deckRowSource, out map[int64]domain.Deck) (map[int64]int, error) {
	index := map[int64]int{}
	for rows.Next() {
		var b domain.Block
		var own blockChoiceColumns
		if err := rows.Scan(&b.ID, &b.DeckID, &b.ThreadID, &b.Type, &b.Content, &b.Status, &b.PanelID,
			&own.choices, &own.blockKeyID, &own.deckNature, &own.deckChoices, &own.deckThreadID, &own.deckKeyID,
			&b.Caption, &b.AttachmentID, &b.UpdatedBy, &b.UpdatedAt, &b.UpdatedByActor.AgentType); err != nil {
			return nil, fmt.Errorf("scan deck turn block: %w", err)
		}
		if err := r.decryptScannedBlock(&b, &own); err != nil {
			return nil, fmt.Errorf("decrypt deck turn block %d: %w", b.ID, err)
		}
		b.Choices = own.resolve(b)
		dk := out[b.DeckID]
		dk.ID = b.DeckID
		dk.Blocks = append(dk.Blocks, b)
		out[b.DeckID] = dk
		index[b.ID] = len(dk.Blocks) - 1
	}
	return index, rows.Err()
}

// attachTurnRemark files an open remark on its block, or on its deck when it has none. A
// remark on a block that is not live (archived) is not read.
func attachTurnRemark(out map[int64]domain.Deck, blockIndex map[int64]int, rm domain.BlockRemark) {
	dk := out[rm.DeckID]
	dk.ID = rm.DeckID
	if rm.BlockID == nil {
		dk.GlobalRemarks = append(dk.GlobalRemarks, rm)
		out[rm.DeckID] = dk
		return
	}
	at, ok := blockIndex[*rm.BlockID]
	if !ok {
		return
	}
	dk.Blocks[at].Remarks = append(dk.Blocks[at].Remarks, rm)
	out[rm.DeckID] = dk
}

func deckTurnBlocksSQL(idsParam string) string {
	return `
		SELECT b.id, b.deck_id, b.thread_id, b.type, b.content, b.status, b.panel_id,
		       b.choices, b.content_key_id, dk.nature, dk.choice, dk.thread_id, dk.content_key_id,
		       b.caption, b.attachment_id, b.updated_by, b.updated_at, COALESCE(ua.agent_type, '')
		FROM blocks b
		JOIN decks dk ON dk.id = b.deck_id
		LEFT JOIN agents ua ON ua.id = b.updated_by
		WHERE b.deck_id = ANY(` + idsParam + `::bigint[]) AND b.archived_at IS NULL
		ORDER BY b.deck_id, b.position ASC, b.id ASC
	`
}

func deckTurnRemarksSQL(idsParam string) string {
	return `
		SELECT br.id, br.block_id, br.deck_id, a.agent_type, br.round, br.at
		FROM block_remarks br
		JOIN agents a ON a.id = br.by_agent
		WHERE br.deck_id = ANY(` + idsParam + `::bigint[]) AND br.resolved_at IS NULL
		ORDER BY br.id ASC
	`
}
