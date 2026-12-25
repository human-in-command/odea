package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

const versionsReadSQL = `
	WITH wanted AS (
	    SELECT d.id AS deck_id, d.round - 1 AS round, d.choice, r.title, r.question,
	           COALESCE(r.nature, d.nature) AS nature, r.panels, d.title AS now_title, d.question AS now_question
	    FROM decks d LEFT JOIN deck_rounds r ON r.deck_id = d.id AND r.round = d.round - 1
	    WHERE d.id = ANY($1::bigint[]) AND d.round > 1
	), placed AS (
	    SELECT w.deck_id, w.round, p.id, p.version, p.position, p.panel_id, p.choices
	    FROM wanted w, jsonb_to_recordset(w.panels) AS p(id BIGINT, version INT, position INT, panel_id BIGINT, choices JSONB)
	    UNION ALL
	    SELECT w.deck_id, w.round, b.id, v.version, v.position, b.panel_id, b.choices
	    FROM wanted w
	    JOIN blocks b ON b.deck_id = w.deck_id
	    JOIN LATERAL (
	        SELECT version, position, archived FROM block_versions
	        WHERE block_id = b.id AND round <= w.round ORDER BY version DESC LIMIT 1
	    ) v ON NOT v.archived
	    WHERE w.panels IS NULL
	)
	SELECT w.deck_id, COALESCE(w.title, w.now_title),
	       CASE WHEN w.panels IS NULL THEN w.now_question ELSE w.question END, w.nature, w.choice,
	       b.id, b.type, p.panel_id, p.choices, v.content, v.caption, v.attachment_id,
	       att.name, att.content_type, att.size_bytes, CASE WHEN a.block_id IS NOT NULL THEN a.status ELSE v.status END
	FROM wanted w
	LEFT JOIN placed p ON p.deck_id = w.deck_id
	LEFT JOIN blocks b ON b.id = p.id
	LEFT JOIN block_versions v ON v.block_id = p.id AND v.version = p.version
	LEFT JOIN attachments att ON att.id = v.attachment_id
	LEFT JOIN LATERAL (
	    SELECT x.block_id, x.status FROM deck_round_answers x
	    WHERE x.deck_id = w.deck_id AND x.round = w.round AND x.block_id = p.id
	    ORDER BY x.at DESC LIMIT 1
	) a ON TRUE
	ORDER BY w.deck_id, p.position, p.id`

func (r *ContentRepo) ListVersionsRead(ctx context.Context, deckIDs []int64) (map[int64]domain.Deck, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, versionsReadSQL, deckIDs)
	if err != nil {
		return nil, fmt.Errorf("list versions read: %w", err)
	}
	defer rows.Close()
	out := make(map[int64]domain.Deck, len(deckIDs))
	for rows.Next() {
		if err := scanVersionRead(rows, out); err != nil {
			return nil, fmt.Errorf("scan version read: %w", err)
		}
	}
	return out, rows.Err()
}

func scanVersionRead(rows pgx.Rows, out map[int64]domain.Deck) error {
	var (
		deck                    domain.Deck
		deckChoices, stored     []byte
		blockID, attID, attSize *int64
		kind                    *string
		b                       domain.Block
		attName, attType        *string
	)
	if err := rows.Scan(&deck.ID, &deck.Title, &deck.Question, &deck.Nature, &deckChoices,
		&blockID, &kind, &b.PanelID, &stored, &b.Content, &b.Caption, &attID,
		&attName, &attType, &attSize, &b.Status); err != nil {
		return err
	}
	if read, ok := out[deck.ID]; ok {
		deck = read
	} else if len(deckChoices) > 0 {
		if err := json.Unmarshal(deckChoices, &deck.Choices); err != nil {
			return err
		}
	}
	if deck.Nature == "decide" && len(deck.Choices) == 0 {
		deck.Choices = domain.DefaultDeckChoices()
	}
	if blockID != nil && kind != nil {
		b.ID, b.DeckID, b.Type, b.AttachmentID = *blockID, deck.ID, *kind, attID
		b.Choices = domain.BlockChoices(b.Type, b.Content, stored, deck.Nature, deck.Choices)
		columns := blockNullableColumns{attName: attName, attCT: attType, attSize: attSize}
		if attName != nil {
			columns.attID = attID
		}
		hydrateBlockAttachment(&b, columns)
		deck.Blocks = append(deck.Blocks, b)
	}
	out[deck.ID] = deck
	return nil
}
