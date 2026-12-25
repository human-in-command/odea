package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

// ListDeckTurnFacts reads the live blocks (choices resolved as the deck shows them) and the
// open remarks of many decks in two queries. A deck with neither still gets an entry.
func (r *ContentRepo) ListDeckTurnFacts(ctx context.Context, deckIDs []int64) (map[int64]domain.Deck, error) {
	out := make(map[int64]domain.Deck, len(deckIDs))
	if len(deckIDs) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	blockRows, err := q.Query(ctx, `
		SELECT b.id, b.deck_id, b.type, b.content, b.status, b.panel_id,
		       b.choices, dk.nature, dk.choice, b.caption, b.attachment_id, b.updated_by, b.updated_at, COALESCE(ua.agent_type, '')
		FROM blocks b
		JOIN decks dk ON dk.id = b.deck_id
		LEFT JOIN agents ua ON ua.id = b.updated_by
		WHERE b.deck_id = ANY($1::bigint[]) AND b.archived_at IS NULL
		ORDER BY b.deck_id, b.position ASC, b.id ASC
	`, deckIDs)
	if err != nil {
		return nil, fmt.Errorf("list deck turn blocks: %w", err)
	}
	blockIndex, err := scanDeckTurnBlocks(blockRows, out)
	blockRows.Close()
	if err != nil {
		return nil, err
	}

	remarkRows, err := q.Query(ctx, `
		SELECT br.id, br.block_id, br.deck_id, a.agent_type, br.round, br.at
		FROM block_remarks br
		JOIN agents a ON a.id = br.by_agent
		WHERE br.deck_id = ANY($1::bigint[]) AND br.resolved_at IS NULL
		ORDER BY br.id ASC
	`, deckIDs)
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
func scanDeckTurnBlocks(rows pgx.Rows, out map[int64]domain.Deck) (map[int64]int, error) {
	index := map[int64]int{}
	for rows.Next() {
		var b domain.Block
		var choices, deckChoices []byte
		var deckNature string
		if err := rows.Scan(&b.ID, &b.DeckID, &b.Type, &b.Content, &b.Status, &b.PanelID,
			&choices, &deckNature, &deckChoices, &b.Caption, &b.AttachmentID, &b.UpdatedBy, &b.UpdatedAt, &b.UpdatedByActor.AgentType); err != nil {
			return nil, fmt.Errorf("scan deck turn block: %w", err)
		}
		cols := blockChoiceColumns{choices: choices, deckNature: deckNature, deckChoices: deckChoices}
		b.Choices = cols.resolve(b)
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
