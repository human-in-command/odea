package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/server/internal/reqcache"
)

const (
	deckTurnBlocksColumnCount = 37
	turnColDeckID             = 1
	turnColThreadID           = 2
	turnColType               = 3
	turnColContent            = 4
	turnColBlockKeyID         = 8
	turnColAttachmentID       = 14
	turnColAttThreadID        = 18
	turnColAttName            = 19
	turnColAttType            = 20
	turnColAttKeyID           = 21
)

func (r *ContentRepo) ListDeckPreparationBlocks(ctx context.Context, deckIDs []int64) (map[int64][]domain.Block, error) {
	out := make(map[int64][]domain.Block, len(deckIDs))
	if len(deckIDs) == 0 {
		return out, nil
	}
	if facts := reqcache.DeckInboxFrom(ctx); facts != nil && facts.Loaded && deckFactsCover(facts, deckIDs) {
		if err := r.fillPrepBlocksFromCache(facts, deckIDs, out); err != nil {
			return nil, err
		}
		return out, nil
	}
	querier := QuerierFromContext(ctx, r.pool)
	rows, err := querier.Query(ctx, `
		SELECT b.id, b.deck_id, b.thread_id, b.type, b.content, b.caption, b.panel_id, b.beside,
		       b.choices, b.content_key_id, dk.nature, dk.choice, dk.thread_id, dk.content_key_id,
		       b.created_by, COALESCE(ca.agent_type, ''),
		       b.updated_by, COALESCE(ua.agent_type, ''),
		       b.writer_session, b.writing_since, b.announced_at, ws.ended_at,
		       ws.agent_id, wa.agent_type, wa.name, wm.name, wa.repo, ws.code, ws.role, b.position
		FROM blocks b
		JOIN decks dk ON dk.id = b.deck_id
		LEFT JOIN agents ca ON ca.id = b.created_by
		LEFT JOIN agents ua ON ua.id = b.updated_by
		LEFT JOIN sessions ws ON ws.id = b.writer_session
		LEFT JOIN agents wa ON wa.id = ws.agent_id
		LEFT JOIN machines wm ON wm.id = wa.machine_id
		WHERE b.deck_id = ANY($1::bigint[]) AND b.archived_at IS NULL
		ORDER BY b.deck_id, b.position ASC, b.id ASC
	`, deckIDs)
	if err != nil {
		return nil, fmt.Errorf("list deck preparation blocks: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			blk   domain.Block
			own   blockChoiceColumns
			claim panelClaimColumns
		)
		if err := rows.Scan(
			&blk.ID, &blk.DeckID, &blk.ThreadID, &blk.Type, &blk.Content, &blk.Caption, &blk.PanelID, &blk.Beside,
			&own.choices, &own.blockKeyID, &own.deckNature, &own.deckChoices, &own.deckThreadID, &own.deckKeyID,
			&blk.CreatedBy, &blk.Author.AgentType,
			&blk.UpdatedBy, &blk.UpdatedByActor.AgentType,
			&claim.sessionID, &claim.since, &claim.announcedAt, &claim.endedAt,
			&claim.agentID, &claim.agentType, &claim.name, &claim.machine, &claim.repo, &claim.code, &claim.role,
			&blk.Position,
		); err != nil {
			return nil, fmt.Errorf("scan deck preparation block: %w", err)
		}
		if err := r.decryptScannedBlock(&blk, &own); err != nil {
			return nil, fmt.Errorf("decrypt deck preparation block %d: %w", blk.ID, err)
		}
		blk.Choices = own.resolve(blk)
		blk.Claim = claim.claim()
		out[blk.DeckID] = append(out[blk.DeckID], blk)
	}
	return out, rows.Err()
}

func (r *ContentRepo) fillPrepBlocksFromCache(facts *reqcache.DeckInboxFacts, deckIDs []int64, out map[int64][]domain.Block) error {
	var missing []int64
	for _, id := range deckIDs {
		if cached, ok := facts.PrepBlocks[id]; ok {
			if len(cached) > 0 {
				out[id] = cached
			}
			continue
		}
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return nil
	}
	rows, ok := loadedDeckRows(facts, deckFactTurnBlocks, turnColDeckID, missing)
	if !ok {
		return fmt.Errorf("deck inbox cache missing turn blocks")
	}
	defer rows.Close()
	prepByDeck := make(map[int64][]domain.Block, len(missing))
	previewByDeck := make(map[int64][]contentports.DeckPreviewBlockRow, len(missing))
	for _, id := range missing {
		prepByDeck[id] = nil
		previewByDeck[id] = nil
	}
	for rows.Next() {
		blk, preview, err := r.scanDeckTurnBlockRow(rows)
		if err != nil {
			return err
		}
		prepByDeck[blk.DeckID] = append(prepByDeck[blk.DeckID], blk)
		previewByDeck[blk.DeckID] = append(previewByDeck[blk.DeckID], preview)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if facts.PrepBlocks == nil {
		facts.PrepBlocks = make(map[int64][]domain.Block, len(missing))
	}
	if facts.PreviewBlocks == nil {
		facts.PreviewBlocks = make(map[int64][]contentports.DeckPreviewBlockRow, len(missing))
	}
	for _, id := range missing {
		facts.PrepBlocks[id] = prepByDeck[id]
		facts.PreviewBlocks[id] = previewByDeck[id]
		if len(prepByDeck[id]) > 0 {
			out[id] = prepByDeck[id]
		}
	}
	return nil
}

// Every requested deck gets an entry, even with no live block or open remark.
func (r *ContentRepo) ListDeckTurnFacts(ctx context.Context, deckIDs []int64) (map[int64]domain.Deck, error) {
	out := make(map[int64]domain.Deck, len(deckIDs))
	if len(deckIDs) == 0 {
		return out, nil
	}
	blockRows, err := r.deckRows(ctx, deckFactTurnBlocks, turnColDeckID, deckIDs, deckTurnBlocksSQL("$1"), deckIDs)
	if err != nil {
		return nil, fmt.Errorf("list deck turn blocks: %w", err)
	}
	blockIndex, err := r.scanDeckTurnBlocks(ctx, deckIDs, blockRows, out)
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

func (r *ContentRepo) scanDeckTurnBlocks(ctx context.Context, deckIDs []int64, rows deckRowSource, out map[int64]domain.Deck) (map[int64]int, error) {
	index := map[int64]int{}
	facts := reqcache.DeckInboxFrom(ctx)
	cacheBlocks := facts != nil && facts.Loaded && deckFactsCover(facts, deckIDs)
	var (
		previewByDeck map[int64][]contentports.DeckPreviewBlockRow
		prepByDeck    map[int64][]domain.Block
	)
	if cacheBlocks {
		previewByDeck = make(map[int64][]contentports.DeckPreviewBlockRow, len(deckIDs))
		prepByDeck = make(map[int64][]domain.Block, len(deckIDs))
		for _, id := range deckIDs {
			previewByDeck[id] = nil
			prepByDeck[id] = nil
		}
	}
	for rows.Next() {
		blk, preview, err := r.scanDeckTurnBlockRow(rows)
		if err != nil {
			return nil, err
		}
		deck := out[blk.DeckID]
		deck.ID = blk.DeckID
		deck.Blocks = append(deck.Blocks, blk)
		out[blk.DeckID] = deck
		index[blk.ID] = len(deck.Blocks) - 1
		if cacheBlocks {
			previewByDeck[blk.DeckID] = append(previewByDeck[blk.DeckID], preview)
			prepByDeck[blk.DeckID] = append(prepByDeck[blk.DeckID], blk)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if cacheBlocks {
		if facts.PreviewBlocks == nil {
			facts.PreviewBlocks = make(map[int64][]contentports.DeckPreviewBlockRow, len(deckIDs))
		}
		if facts.PrepBlocks == nil {
			facts.PrepBlocks = make(map[int64][]domain.Block, len(deckIDs))
		}
		for _, id := range deckIDs {
			facts.PreviewBlocks[id] = previewByDeck[id]
			facts.PrepBlocks[id] = prepByDeck[id]
		}
	}
	return index, nil
}

func (r *ContentRepo) scanDeckTurnBlockRow(rows deckRowSource) (domain.Block, contentports.DeckPreviewBlockRow, error) {
	var (
		b       domain.Block
		own     blockChoiceColumns
		claim   panelClaimColumns
		preview contentports.DeckPreviewBlockRow
	)
	if err := rows.Scan(
		&b.ID, &b.DeckID, &b.ThreadID, &b.Type, &b.Content, &b.Status, &b.PanelID,
		&own.choices, &own.blockKeyID, &own.deckNature, &own.deckChoices, &own.deckThreadID, &own.deckKeyID,
		&b.Caption, &b.AttachmentID, &b.UpdatedBy, &b.UpdatedAt, &b.UpdatedByActor.AgentType,
		&preview.AttachmentThreadID, &preview.AttachmentName, &preview.AttachmentContentType, &preview.AttachmentContentKeyID,
		&b.Beside, &b.Position, &b.CreatedBy, &b.Author.AgentType,
		&claim.sessionID, &claim.since, &claim.announcedAt, &claim.endedAt,
		&claim.agentID, &claim.agentType, &claim.name, &claim.machine, &claim.repo, &claim.code, &claim.role,
	); err != nil {
		return b, preview, fmt.Errorf("scan deck turn block: %w", err)
	}
	if err := r.decryptScannedBlock(&b, &own); err != nil {
		return b, preview, fmt.Errorf("decrypt deck turn block %d: %w", b.ID, err)
	}
	b.Choices = own.resolve(b)
	b.Claim = claim.claim()
	preview.DeckID = b.DeckID
	preview.BlockType = b.Type
	preview.AttachmentID = b.AttachmentID
	if b.Type == "text" && b.Content != nil {
		preview.Content = domain.TruncateRunes(*b.Content, 2048)
	}
	return b, preview, nil
}

// A remark on an archived block is not read.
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
		       b.caption, b.attachment_id, b.updated_by, b.updated_at, COALESCE(ua.agent_type, ''),
		       COALESCE(a.thread_id, 0), COALESCE(a.name, ''), COALESCE(a.content_type, ''), a.content_key_id,
		       b.beside, b.position, b.created_by, COALESCE(ca.agent_type, ''),
		       b.writer_session, b.writing_since, b.announced_at, ws.ended_at,
		       ws.agent_id, wa.agent_type, wa.name, wm.name, wa.repo, ws.code, ws.role
		FROM blocks b
		JOIN decks dk ON dk.id = b.deck_id
		LEFT JOIN agents ua ON ua.id = b.updated_by
		LEFT JOIN attachments a ON a.id = b.attachment_id
		LEFT JOIN agents ca ON ca.id = b.created_by
		LEFT JOIN sessions ws ON ws.id = b.writer_session
		LEFT JOIN agents wa ON wa.id = ws.agent_id
		LEFT JOIN machines wm ON wm.id = wa.machine_id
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
